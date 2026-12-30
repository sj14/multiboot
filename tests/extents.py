"""Check the initrd's dm-linear tables against file contents without root."""
import os
from pathlib import Path
import subprocess as sp
import tempfile

from FATtools import Volume


def run(*args):
    sp.run(args, check=True, stdout=sp.DEVNULL)


def verify(expected):
    image = Path('exfat.img')
    args = ['multiboot/exfat', image, '/isos/test.iso']
    table = sp.check_output(args, text=True).splitlines()
    assert len(table) >= 2, 'expected multiple file extents'
    result = bytearray()
    with image.open('rb') as disk:
        for line in table:
            logical, count, target, device, physical = line.split()
            assert int(logical) * 512 == len(result) and target == 'linear'
            length = int(count) * 512
            assert device == str(image)
            disk.seek(int(physical) * 512)
            result.extend(disk.read(length))
    assert result == expected
    args[2] = '/isos/missing.iso'
    assert sp.run(args).returncode != 0


def fragmented_exfat(first, last):
    run('truncate', '-s', '64M', 'exfat.img')
    run('mkfs.exfat', 'exfat.img')
    volume = Volume.vopen('exfat.img', 'r+b')
    directory = volume.mkdir('isos')
    test = directory.create('test.iso')
    test.write(first)
    filler = directory.create('filler')
    filler.write(bytes(65536))
    filler.close()
    test.write(last)
    test.close()
    volume.flush()
    Volume.vclose(volume)


with tempfile.TemporaryDirectory() as work:
    os.chdir(work)
    run('bsdtar', '-xf', Path(os.environ['INITRDS']) / 'multiboot.cpio', 'multiboot')
    first = b'a' * 65536
    last = b'b' * 2048
    fragmented_exfat(first, last)
    verify(first + last)
