"""Boot a verified FreeBSD amd64 ISO from contiguous and fragmented exFAT."""
import os
from pathlib import Path
import sys
import tempfile

from FATtools import Volume
from check import boot, run, scripts


def make_usb(source, fragmented):
    size = source.stat().st_size // (1024 * 1024) + 128
    run('truncate', '-s', f'{size}M', 'data.img')
    run('mkfs.exfat', 'data.img')
    volume = Volume.vopen('data.img', 'r+b')
    directory = volume.mkdir('isos')
    target = directory.create('second.iso')
    with source.open('rb') as iso:
        target.write(iso.read(1024 * 1024))
        if fragmented:
            gap = directory.create('gap')
            gap.write(bytes(1024 * 1024))
            gap.close()
        while chunk := iso.read(1024 * 1024):
            target.write(chunk)
    target.close()
    volume.flush()
    Volume.vclose(volume)
    run(scripts / 'image.sh')


source = Path(sys.argv[1]).resolve(strict=True)
os.environ['FIRMWARE'] = 'uefi'
for fragmented in (False, True):
    with tempfile.TemporaryDirectory() as work:
        os.chdir(work)
        make_usb(source, fragmented)
        log = boot('second.iso', 'Welcome to FreeBSD!', usb=True)
        extents = 2 if fragmented else 1
        device = b'concat/dt' if fragmented else b'dt0.nop'
        assert f'EFI DVD, {extents} extents'.encode() in log
        assert b'Trying to mount root from cd9660:/dev/' + device in log
        print(f'FreeBSD installer reached with {extents} extent(s)', flush=True)
