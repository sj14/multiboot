"""Exercise GRUB with fresh firmware state and a single virtual USB drive."""
from pathlib import Path
import subprocess as sp
import tempfile
import time
import os
import selectors
import shutil

scripts = Path(__file__).resolve().parent


def boot(expected, marker, assisted):
    command = [scripts / 'boot.sh', 'usb.img']
    with sp.Popen(command, stdin=sp.PIPE, stdout=sp.PIPE) as vm:
        log = b''
        sent = False
        escaped = False
        deadline = time.monotonic() + 180
        try:
            with selectors.DefaultSelector() as selector:
                selector.register(vm.stdout, selectors.EVENT_READ)
                while time.monotonic() < deadline and selector.select(deadline - time.monotonic()):
                    chunk = os.read(vm.stdout.fileno(), 8192)
                    if not chunk:
                        break
                    log += chunk
                    if b"BdsDxe: failed to load" in log:
                        raise RuntimeError(f"Firmware failed to load USB: {log[-500:]}")
                    if b'Scan complete' not in log:
                        continue
                    for name in ('first.iso', 'second.iso', 'unknown.iso'):
                        assert (f'Found /isos/{name}'.encode() in log) == (expected == name)
                    if b'Press Esc within' in log and not escaped:
                        assert assisted
                        vm.stdin.write(b'\x1b')
                        vm.stdin.flush()
                        escaped = True
                    if not marker or marker.encode() in log:
                        assert escaped == assisted
                        return
                    if not sent and b'Return to firmware' in log:
                        vm.stdin.write(b'\r')
                        vm.stdin.flush()
                        sent = True
            raise RuntimeError(f'Boot failed: {log[-1500:]}')
        finally:
            vm.terminate()


def run(*args):
    sp.run(args, check=True)


def check(filesystem):
    os.environ["DATA_FS"] = filesystem
    run('truncate', '-s', '1G', 'data.img')
    if filesystem == 'exfat':
        run('mkfs.exfat', 'data.img')
    else:
        Path('data/isos').mkdir(parents=True)
    cfg = Path('tree/boot/grub/loopback.cfg')
    cfg.parent.mkdir(parents=True)
    for name in ('first.iso', 'second.iso', 'unknown.iso', None):
        files = []
        marker = None
        if name:
            if name == 'unknown.iso':
                cfg.unlink()
                marker = 'Unsupported ISO'
            else:
                marker = f'Loaded /isos/{name}'
                cfg.write_text('echo "Loaded $iso_path"\nsleep 10\n')
            label = 'TEST'
            if name == 'second.iso':
                label = 'Ubuntu-Server 26.04.1 LTS amd64'
                Path('tree/casper').mkdir()
                Path('tree/casper/vmlinuz').touch()
                Path('tree/casper/initrd').touch()
            run('xorriso', '-as', 'mkisofs', '-quiet', '-R', '-V', label, '-o', name, 'tree')
            files.append(name)
        if filesystem == 'exfat':
            run('python3', '-Wignore::SyntaxWarning', scripts / 'data.py', *files)
        else:
            if name:
                shutil.copyfile(name, Path('data/isos') / name)
            run('mkfs.ext4', '-q', '-F', '-d', 'data', 'data.img')
            if name:
                (Path('data/isos') / name).unlink()
        run(scripts / 'image.sh')
        boot(name, marker, assisted=(name == 'second.iso' and filesystem == 'exfat'))
        Path('usb.img').unlink()
        Path('esp.img').unlink()


for filesystem in ('ext4', 'exfat'):
    with tempfile.TemporaryDirectory() as work:
        os.chdir(work)
        check(filesystem)
        os.chdir(scripts)
