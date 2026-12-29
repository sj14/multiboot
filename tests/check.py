"""Exercise GRUB with fresh firmware state and a single virtual USB drive."""
from pathlib import Path
import subprocess as sp
import tempfile
import time
import os
import selectors

scripts = Path(__file__).resolve().parent


def boot(expected, marker=None):
    with sp.Popen([scripts / 'boot.sh', 'usb.img'], stdin=sp.PIPE, stdout=sp.PIPE) as vm:
        log = b''
        sent = False
        deadline = time.monotonic() + 90
        try:
            with selectors.DefaultSelector() as selector:
                selector.register(vm.stdout, selectors.EVENT_READ)
                while time.monotonic() < deadline and selector.select(60):
                    chunk = os.read(vm.stdout.fileno(), 8192)
                    if not chunk:
                        break
                    log += chunk
                    if b'Scan complete' not in log:
                        continue
                    for name in ('first.iso', 'second.iso'):
                        assert (f'Found /isos/{name}'.encode() in log) == (expected == name)
                    if not marker or marker.encode() in log:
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


with tempfile.TemporaryDirectory() as work:
    os.chdir(work)
    run('truncate', '-s', '128M', 'data.img')
    run('mkfs.exfat', 'data.img')
    cfg = Path('tree/boot/grub/loopback.cfg')
    cfg.parent.mkdir(parents=True)
    for name in ('first.iso', 'second.iso', None):
        files = []
        marker = None
        if name:
            marker = f'Loaded {name}'
            cfg.write_text(f'echo "{marker}"\nsleep 10\n')
            run('xorriso', '-as', 'mkisofs', '-quiet', '-R', '-o', name, 'tree')
            files.append(name)
        run('python3', '-Wignore::SyntaxWarning', scripts / 'data.py', *files)
        run(scripts / 'image.sh')
        boot(name, marker)
        Path('usb.img').unlink()
        Path('esp.img').unlink()
