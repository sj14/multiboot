"""Exercise GRUB with fresh firmware state and the same disk image on USB or VirtIO."""
from pathlib import Path
import subprocess as sp
import tempfile
import time
import os
import re
import selectors
import shutil
import hashlib
import lzma

scripts = Path(__file__).resolve().parent
nested_iso = 'Linux/Ubuntu LTS/Live/second image.iso'
images = ('first.iso', nested_iso, 'unknown.iso', 'windows.Iso')
empty_menu = 'No ISOs found. Copy .iso files to MBDATA/isos/'
usb_failure = re.compile(rb'BdsDxe: failed to load [^\r\n]*(?:QEMU USB|USB\()[^\r\n]*[\r\n]')


class FirmwareLoadError(RuntimeError):
    pass


def boot(expected, marker, native=False, *, usb=False):
    # OVMF occasionally fails to enumerate the emulated USB drive. Retry
    # the identical disk once, only for this specific pre-GRUB error.
    try:
        return boot_once(expected, marker, native, usb)
    except FirmwareLoadError as error:
        print(f'{error}; retrying with fresh firmware state', flush=True)
        return boot_once(expected, marker, native, usb)


def boot_once(expected, marker, native, usb):
    if usb:
        command = [scripts / 'boot.sh', 'usb.img']
    else:
        command = [scripts / 'boot.sh', '--no-usb', '-drive',
                   'if=virtio,format=raw,snapshot=on,file=usb.img']
    print(f"Boot: {os.environ['FIRMWARE']} via {'USB' if usb else 'VirtIO'}", flush=True)
    env = dict(os.environ, MEMORY='1024')
    platform_label = {
        'arm64': b'(arm64, UEFI)',
        'ia32': b'(IA32, UEFI)',
        'bios': b'(x86_64, BIOS)',
        'uefi': b'(x86_64, UEFI)',
    }[env['FIRMWARE']]
    with sp.Popen(command, env=env, stdin=sp.PIPE, stdout=sp.PIPE, stderr=sp.STDOUT) as vm:
        log = b''
        sent = False
        method_selected = False
        deadline = time.monotonic() + 180
        try:
            with selectors.DefaultSelector() as selector:
                selector.register(vm.stdout, selectors.EVENT_READ)
                while time.monotonic() < deadline and selector.select(deadline - time.monotonic()):
                    chunk = os.read(vm.stdout.fileno(), 8192)
                    if not chunk:
                        break
                    log += chunk
                    if b'Reboot and try another boot method' in log:
                        raise RuntimeError(f'Early init failed: {log[-1500:]}')
                    if b'Scan complete' not in log:
                        # Wait for the complete OVMF line, including device and status.
                        failure = usb_failure.search(log)
                        if failure:
                            raise FirmwareLoadError(failure.group().decode(errors='replace').strip())
                        continue
                    for name in images:
                        assert (f'Found /isos/{name}'.encode() in log) == (expected == name)
                    assert b'Found /isos/._' not in log
                    if not method_selected and b'(recommended)' in log:
                        vm.stdin.write(b'n' if native else b'\r')
                        vm.stdin.flush()
                        method_selected = True
                    if marker.encode() in log:
                        if sent:
                            assert b'Return to firmware ' + platform_label in log, log[-1500:]
                        assert (b'MBDATA/isos/' in log) == (expected is None)
                        if native:
                            assert method_selected
                        return log
                    if not sent and b'Return to firmware' in log:
                        vm.stdin.write(b'\r')
                        vm.stdin.flush()
                        sent = True
            raise RuntimeError(f'Boot failed: {log[-1500:]}')
        finally:
            vm.terminate()
            if os.environ.get('BOOT_LOG'):
                with open(os.environ['BOOT_LOG'], 'ab') as output:
                    output.write(f"\n{env['FIRMWARE']} {command} {expected} {marker}\n".encode())
                    output.write(log)


def run(*args):
    sp.run(args, check=True)


def linux(firmware, assisted, *, dvd=False, overlay=False):
    # Boot the same kernel with native loopback and assisted GRUB menus.
    run('truncate', '-s', '128M', 'data.img')
    run('mkfs.exfat', 'data.img')
    tree = Path('tree')
    cfg = tree / 'boot/grub' / ('grub.cfg' if assisted else 'loopback.cfg')
    cfg.parent.mkdir(parents=True)
    arch, console = ('AMD64', 'ttyS0,115200') if firmware != 'arm64' else ('ARM', 'ttyAMA0')
    cfg.write_text(f'linux /Image console={console}\ninitrd /initrd\nboot\n')
    shutil.copyfile(os.environ[f'{arch}_KERNEL'], tree / 'Image')
    shutil.copy(os.environ[f'{arch}_BUSYBOX'], 'sh')
    marker = f'{arch} userspace reached'
    files = ['init', 'sh']
    if assisted:
        shutil.copyfile(scripts / 'linux-init.sh', 'init')
        os.link('sh', 'busybox')
        drivers = Path(os.environ[f'{arch}_DRIVERS'])
        modules = ['md/dm-mod']
        if arch == 'AMD64':
            modules.extend(['scsi/scsi_common', 'scsi/scsi_mod', 'scsi/sd_mod',
                            'usb/storage/usb-storage', 'usb/host/xhci-hcd', 'usb/host/xhci-pci'])
        if dvd and (drivers.parent / 'fs/isofs/isofs.ko.xz').exists():
            modules.extend(['cdrom/cdrom', '../fs/isofs/isofs'])
        Path('bin').mkdir()
        Path('bin/modprobe').write_text('#!/sh\n[ "$2" != xhci_pci ] || . /modules.sh\n')
        Path('bin/modprobe').chmod(0o755)
        files.extend(['bin', 'bin/modprobe', 'busybox', 'modules.sh'])
        with open('modules.sh', 'w') as script:
            for name in modules:
                target = Path(name).name + '.ko'
                with lzma.open(drivers / (name + '.ko.xz')) as module:
                    Path(target).write_bytes(module.read())
                files.append(target)
                script.write(f'/busybox insmod /{target}\n')
    else:
        Path('init').write_text(f'#!/sh\necho "{marker}"\nexec /sh\n')
    Path('init').chmod(0o755)
    with (tree / 'initrd').open('wb') as archive:
        sp.run(['cpio', '-o', '-H', 'newc'], input='\n'.join(files) + '\n',
               text=True, stdout=archive, check=True)
    if dvd:
        make_dvd(tree, overlay)
    else:
        run('xorriso', '-as', 'mkisofs', '-quiet', '-R', '-o', 'linux.ISO', tree)
        run('python3', '-Wignore::SyntaxWarning', scripts / 'data.py', 'linux.ISO')
    run(scripts / 'image.sh')
    os.environ['FIRMWARE'] = firmware
    if assisted:
        # Verify every byte read through the guest's Device Mapper table.
        with open('linux.ISO', 'rb') as iso:
            marker = hashlib.file_digest(iso, 'sha256').hexdigest()
    log = boot('linux.ISO', marker, usb=True)
    if dvd:
        assert b'Multiboot: restoring /init' in log
        assert (b'expected initrd checked' in log) == overlay
        assert b'EFI DVD, 102 extents' in log


def make_dvd(tree, overlay):
    """Boot an independent GRUB and cross the prototype's 100-extent limit."""
    from FATtools import Volume

    initrd = '(memdisk)/initrd'
    if overlay:
        initrd = '/images/pxeboot/initrd.img'
        target = tree / initrd.lstrip('/')
        target.parent.mkdir(parents=True)
        (tree / 'initrd').rename(target)
    Path('dvd.cfg').write_text('linux (memdisk)/Image console=ttyS0,115200\n'
                               + (f'search --file --set=root {initrd}\n' if overlay else '')
                               + f'initrd {initrd}\nboot\n')
    run('grub-mkstandalone', '-O', 'x86_64-efi', '--locales=', '--fonts=', '--themes=',
        '--modules=linux iso9660 search search_fs_file', '-o', 'loader.efi',
        'boot/grub/grub.cfg=dvd.cfg', 'Image=tree/Image',
        *([] if overlay else ['initrd=tree/initrd']))
    esp = tree / 'dvd.img'
    run('truncate', '-s', '64M', esp)
    run('mkfs.fat', esp)
    run('mmd', '-i', esp, '::EFI', '::EFI/BOOT')
    run('mcopy', '-i', esp, 'loader.efi', '::EFI/BOOT/BOOTX64.EFI')
    run('xorriso', '-as', 'mkisofs', '-quiet', '-R', '-e', 'dvd.img',
        '-no-emul-boot', '-o', 'linux.ISO', tree)
    volume = Volume.vopen('data.img', 'r+b')
    directory = volume.mkdir('isos')
    target = directory.create('linux.ISO')
    with open('linux.ISO', 'rb') as iso:
        for i in range(101):
            target.write(iso.read(65536))
            gap = directory.create(f'gap{i}')
            gap.write(bytes(4096))
            gap.close()
        target.write(iso.read())
    target.close()
    volume.flush()
    Volume.vclose(volume)


def check_efi(firmware):
    from FATtools import Volume

    os.environ['FIRMWARE'] = firmware
    run('truncate', '-s', '64M', 'data.img')
    run('mkfs.exfat', 'data.img')
    options = ['-O', 'x86_64-efi']
    config = 'serial --speed=115200\nterminal_output serial\n'
    if firmware == 'arm64':
        options = ['-O', 'arm64-efi', '-d', os.environ['ARM_GRUB_MODULES']]
        config = ''
    Path('app.cfg').write_text(config + 'echo "Standalone EFI started"\nsleep 10\n')
    run('grub-mkstandalone', *options, '--locales=', '--fonts=', '--themes=',
        '-o', 'app.Efi', 'boot/grub/grub.cfg=app.cfg')
    volume = Volume.vopen('data.img', 'r+b')
    volume.mkdir('isos')
    folder = volume.mkdir('efi').mkdir('Tools')
    folder.create('._app.Efi').close()
    Volume.copy_in(['app.Efi'], folder)
    volume.flush()
    Volume.vclose(volume)
    run(scripts / 'image.sh')
    log = boot('app.Efi', 'Standalone EFI started', usb=True)
    assert b'Found /efi/Tools/app.Efi' in log
    assert b'Found /efi/Tools/._' not in log


def check():
    run('truncate', '-s', '64M', 'data.img')
    cfg = Path('tree/boot/grub/loopback.cfg')
    cfg.parent.mkdir(parents=True)
    for name in (*images, None):
        run('mkfs.exfat', 'data.img')
        print(f'Boot test: {name or "empty directory"}', flush=True)
        files = []
        marker = empty_menu
        if name:
            if name == 'windows.Iso':
                for path in ('sources/boot.wim', 'efi/microsoft/boot/bcd'):
                    file = Path('tree') / path
                    file.parent.mkdir(parents=True, exist_ok=True)
                    file.touch()
                marker = 'Windows installation image missing'
            elif name == 'unknown.iso':
                cfg.unlink()
                marker = 'Unsupported ISO'
            else:
                marker = f'Loaded /isos/{name}'
                cfg.write_text('echo "Loaded $iso_path"\nsleep 10\n')
            menu = cfg.with_name('grub.cfg')
            Path(name).parent.mkdir(parents=True, exist_ok=True)
            if name == nested_iso:
                menu.write_text('echo "Original GRUB menu"\nsleep 10\n')
            run('xorriso', '-as', 'mkisofs', '-quiet', '-R', '-o', name, 'tree')
            menu.unlink(missing_ok=True)
            files.append(name)
            if name == 'first.iso':
                metadata = Path('._first.iso')
                metadata.write_bytes(b'AppleDouble metadata')
                files.append(metadata)
        run('python3', '-Wignore::SyntaxWarning', scripts / 'data.py', *files)
        run(scripts / 'image.sh')
        for firmware in ('arm64', 'bios', 'uefi', 'ia32'):
            os.environ['FIRMWARE'] = firmware
            if name == 'first.iso':
                # Exercise removable USB boot once per firmware, through ISO selection.
                boot(name, marker, usb=True)
            elif name == nested_iso:
                boot(name, 'Original GRUB menu')
                boot(name, marker, native=True)
            elif name == 'windows.Iso' and firmware in ('arm64', 'ia32'):
                boot(name, 'Windows Setup requires x86-64 UEFI')
            elif name == 'windows.Iso' and firmware == 'bios':
                boot(name, 'Windows Setup requires UEFI')
            else:
                boot(name, marker)
        Path('usb.img').unlink()
        Path('esp.img').unlink()


if __name__ == '__main__':
    for firmware in ('uefi', 'arm64'):
        with tempfile.TemporaryDirectory() as work:
            os.chdir(work)
            check_efi(firmware)
            os.chdir(scripts)
    for overlay in (False, True):
        with tempfile.TemporaryDirectory() as work:
            os.chdir(work)
            linux('uefi', True, dvd=True, overlay=overlay)
            os.chdir(scripts)
    for firmware in ('ia32', 'arm64'):
        for assisted in (True, False):
            with tempfile.TemporaryDirectory() as work:
                os.chdir(work)
                linux(firmware, assisted)
                os.chdir(scripts)
    with tempfile.TemporaryDirectory() as work:
        os.chdir(work)
        check()
        os.chdir(scripts)
