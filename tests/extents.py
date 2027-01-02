"""Reconstruct an ISO from the actual GRUB mapping on a virtual disk."""
import os
from pathlib import Path
import re
import sys
import tempfile

from FATtools import Volume
from check import boot, run, scripts


def make_image(expected, layout):
    run('truncate', '-s', '5G' if layout == 'large' else '64M', 'data.img')
    run('mkfs.exfat', 'data.img')
    volume = Volume.vopen('data.img', 'r+b')
    directory = volume.mkdir('isos')
    test = directory.create('second.iso')
    if layout == 'large':
        test.write(expected)
        test.ftruncate(1 << 32)
    else:
        test.write(expected[:65536])
    if layout in ('fragmented', 'large'):
        filler = directory.create('filler')
        filler.write(bytes(65536))
        filler.close()
    test.write(expected[-2048:] if layout == 'large' else expected[65536:])
    test.close()
    if layout == 'incomplete':
        entry = directory.find('second.iso')
        entry.u64ValidDataLength -= 512
        directory.stream.seek(entry._pos)
        directory.stream.write(entry.pack())
    volume.flush()
    Volume.vclose(volume)
    if layout == 'dirty':
        with open('data.img', 'r+b') as disk:
            disk.seek(106)  # exFAT VolumeFlags, excluded from the boot checksum
            disk.write(b'\x02')
    run(scripts / 'image.sh')


def verify(expected, firmware, layout):
    os.environ['FIRMWARE'] = firmware
    log = boot('second.iso', 'End of map')
    text = log.split(b'Start of map')[-1].split(b'End of map')[0]
    extents = re.findall(rb'(\d+) (\d+)', text)
    if layout in ('dirty', 'incomplete'):
        assert b'unsafe exFAT mapping' in text and not extents, text
        return
    assert len(extents) == (2 if layout in ('fragmented', 'large') else 1), text
    result = bytearray()
    with open('data.img', 'rb') as disk:
        if layout == 'large':
            # Check both sides of 4 GiB without reading the zero padding.
            first, last = extents
            assert int(first[1]) * 512 == 1 << 32 and int(last[1]) == 4, text
            disk.seek(int(first[0]) * 512)
            assert disk.read(len(expected)) == expected
            disk.seek(int(last[0]) * 512)
            assert disk.read(2048) == expected[-2048:]
            return
        for start, count in extents:
            disk.seek(int(start) * 512)
            result.extend(disk.read(int(count) * 512))
    assert result == expected, (firmware, extents)


with tempfile.TemporaryDirectory() as work:
    os.chdir(work)
    menu = Path('tree/boot/grub/grub.cfg')
    menu.parent.mkdir(parents=True)
    menu.write_text('if [ "$grub_cpu" != arm64 ]; then terminal_output serial; fi\n'
                    'echo "Start of map"\n'
                    'cat (proc)/disktrove.map\necho "End of map"\nsleep 10\n')
    Path('tree/payload').write_bytes(os.urandom(256 * 1024))
    run('xorriso', '-as', 'mkisofs', '-quiet', '-R', '-o', 'second.iso', 'tree')
    expected = Path('second.iso').read_bytes()
    layouts = ['contiguous', 'fragmented', 'incomplete', 'dirty']
    if '--large' in sys.argv:
        layouts.append('large')
    for layout in layouts:
        print(f'GRUB map test: {layout}', flush=True)
        make_image(expected, layout)
        for firmware in ('bios', 'uefi', 'ia32', 'arm64'):
            verify(expected, firmware, layout)
        Path('usb.img').unlink()
        Path('esp.img').unlink()
        Path('data.img').unlink()
