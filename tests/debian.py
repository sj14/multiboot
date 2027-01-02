"""Install a local Debian Netinst ISO offline and boot the resulting disk."""
import os
from pathlib import Path
import selectors
import subprocess as sp
import sys
import tempfile
import time

from check import FirmwareLoadError, usb_failure

scripts = Path(__file__).resolve().parent


def boot(install, log):
    media = 'usb.img' if install else '--no-usb'
    command = [scripts / 'boot.sh', media,
               '-drive', 'if=virtio,format=raw,file=target.img,cache=writeback']
    deadline = time.monotonic() + (900 if install else 180)
    entered = False
    assisted = False
    mounted = False
    recent = b''
    with sp.Popen(command, stdin=sp.PIPE, stdout=sp.PIPE) as vm:
        try:
            with selectors.DefaultSelector() as selector:
                selector.register(vm.stdout, selectors.EVENT_READ)
                while time.monotonic() < deadline and selector.select(deadline - time.monotonic()):
                    chunk = os.read(vm.stdout.fileno(), 8192)
                    if not chunk:
                        if install and vm.wait(timeout=10) == 0 and mounted:
                            return
                        break
                    log.write(chunk)
                    recent = recent[-4096:] + chunk
                    if install and not entered and usb_failure.search(recent):
                        raise FirmwareLoadError('OVMF could not load USB drive')
                    if b'DiskTrove test: installer mounted ISO' in recent:
                        mounted = True
                    errors = (b'!! ERROR:', b'Reboot and try another boot method', b"Prompt: '?'", b'[Press enter to continue]')
                    if any(error in recent for error in errors):
                        raise RuntimeError(f'Installer failed: {recent[-600:]!r}')
                    if install and not entered and b'Return to firmware' in recent:
                        vm.stdin.write(b'\r')
                        vm.stdin.flush()
                        entered = True
                    # The injected preseed entry reads the parent GRUB's USB disk.
                    if install and not assisted and b'Assisted [a]' in recent:
                        vm.stdin.write(b'a')
                        vm.stdin.flush()
                        assisted = True
                    if not install and b' login:' in recent:
                        return
            raise RuntimeError(f'{media} boot failed or timed out: {recent[-600:]!r}')
        finally:
            vm.terminate()


iso = Path(sys.argv[1]).resolve(strict=True)
os.environ.update(FIRMWARE='uefi', SERIAL='stdio', OVMF_VARS_DRIVE='file=vars.fd', MEMORY='1536')
with tempfile.TemporaryDirectory() as work:
    os.chdir(work)
    sp.run(['xorriso', '-indev', iso, '-outdev', 'live.iso',
            '-map', scripts / 'debian.cfg', '/boot/grub/grub.cfg'], check=True)
    size = Path('live.iso').stat().st_size // 1048576 + 256
    sp.run(['truncate', '-s', f'{size}M', 'data.img'], check=True)
    sp.run(['mkfs.exfat', 'data.img'], check=True)
    sp.run([sys.executable, '-Wignore::SyntaxWarning', scripts / 'data.py', 'live.iso'], check=True)
    sp.run([scripts / 'image.sh', '--debian-install'], check=True)
    sp.run(['truncate', '-s', '32G', 'target.img'], check=True)
    with tempfile.NamedTemporaryFile(prefix='debian-', suffix='.log', delete=False, buffering=0) as log:
        print(f'Installing Debian; serial log: {log.name}', flush=True)
        for attempt in range(2):
            Path('vars.fd').write_bytes((Path(os.environ['OVMF']) / 'OVMF_VARS.fd').read_bytes())
            try:
                boot(True, log)
                break
            except FirmwareLoadError:
                if attempt:
                    raise
                print('Retrying USB boot with fresh firmware state', flush=True)
        print('Booting installed system without USB', flush=True)
        boot(False, log)
        print('Debian login prompt reached')
