"""Pass the first initramfs containing init or the compressed remainder to tar."""
import mmap
import shutil
import sys


def align(offset):
    return (offset + 3) & ~3


def main_archive(data):
    offset = 0
    while data[offset:offset + 6] in (b'070701', b'070702'):
        start = offset
        while True:
            header = data[offset:offset + 110]
            if len(header) != 110 or header[:6] not in (b'070701', b'070702'):
                raise ValueError('invalid newc header')
            size = int(header[54:62], 16)
            namesize = int(header[94:102], 16)
            offset += 110
            name = data[offset:offset + namesize]
            if name in (b'init\0', b'./init\0'):
                return start
            offset = align(align(offset + namesize) + size)
            if name == b'TRAILER!!!\0':
                break
        while offset < len(data) and data[offset] == 0:
            offset += 1
    return offset


with open(sys.argv[1], 'rb') as source:
    with mmap.mmap(source.fileno(), 0, access=mmap.ACCESS_READ) as data:
        source.seek(main_archive(data))
    shutil.copyfileobj(source, sys.stdout.buffer)
