"""Exercise GRUB with fresh firmware state and a single virtual USB drive."""
from pathlib import Path
import subprocess as sp
import tempfile
import time
import os
import re
import selectors
import shutil

scripts = Path(__file__).resolve().parent
images = ('first.iso', 'second.iso', 'unknown.iso', 'windows.iso')
usb_failure = re.compile(rb'BdsDxe: failed to load [^\r\n]*(?:QEMU USB|USB\()[^\r\n]*[\r\n]')


class FirmwareLoadError(RuntimeError):
    pass


def boot(expected, marker, escape=False):
    # OVMF occasionally fails to enumerate the emulated USB drive. Retry
    # the identical disk once, only for this specific pre-GRUB error.
    try:
        boot_once(expected, marker, escape)
    except FirmwareLoadError as error:
        print(f'{error}; retrying with fresh firmware state', flush=True)
        boot_once(expected, marker, escape)


def boot_once(expected, marker, escape):
    command = [scripts / 'boot.sh', 'usb.img']
    env = dict(os.environ, MEMORY='1024')
    if env['FIRMWARE'] == 'uefi':
        # Protect OVMF's USB timeout from host scheduling. SeaBIOS needs
        # a real-time clock for the interruptible GRUB countdown.
        # Pace the guest clock so USB timeouts cannot race ahead of host I/O.
        command.extend(['-icount', 'shift=3,sleep=on'])
        env['ACCEL'] = 'tcg'
    with sp.Popen(command, env=env, stdin=sp.PIPE, stdout=sp.PIPE) as vm:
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
                    if b'Scan complete' not in log:
                        # Wait for the complete OVMF line, including device and status.
                        failure = usb_failure.search(log)
                        if failure:
                            raise FirmwareLoadError(failure.group().decode(errors='replace').strip())
                        continue
                    for name in images:
                        assert (f'Found /isos/{name}'.encode() in log) == (expected == name)
                    if escape and b'Press Esc within' in log and not escaped:
                        vm.stdin.write(b'\x1b')
                        vm.stdin.flush()
                        escaped = True
                    if not marker or marker.encode() in log:
                        assert escaped == escape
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
    for name in (*images, None):
        print(f'Boot test: {filesystem}, {name or "empty directory"}', flush=True)
        files = []
        marker = None
        if name:
            if name == 'windows.iso':
                for path in ('sources/boot.wim', 'efi/microsoft/boot/bcd'):
                    file = Path('tree') / path
                    file.parent.mkdir(parents=True, exist_ok=True)
                    file.touch()
                marker = ('Windows installation image missing' if filesystem == 'exfat'
                          else 'Windows Setup requires an exFAT data partition')
            elif name == 'unknown.iso':
                cfg.unlink()
                marker = 'Unsupported ISO'
            else:
                marker = f'Loaded /isos/{name}'
                cfg.write_text('echo "Loaded $iso_path"\nsleep 10\n')
            menu = cfg.with_name('grub.cfg')
            if name == 'second.iso':
                menu.write_text('echo "Original GRUB menu"\nsleep 10\n')
            run('xorriso', '-as', 'mkisofs', '-quiet', '-R', '-o', name, 'tree')
            menu.unlink(missing_ok=True)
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
        for firmware in ('bios', 'uefi'):
            print(f'Firmware: {firmware}', flush=True)
            os.environ['FIRMWARE'] = firmware
            if name == 'second.iso':
                boot(name, 'Original GRUB menu')
                boot(name, marker, escape=True)
            elif name == 'windows.iso' and firmware == 'bios':
                boot(name, 'Windows Setup requires UEFI')
            else:
                boot(name, marker)
        Path('usb.img').unlink()
        Path('esp.img').unlink()


for filesystem in ('ext4', 'exfat'):
    with tempfile.TemporaryDirectory() as work:
        os.chdir(work)
        check(filesystem)
        os.chdir(scripts)
