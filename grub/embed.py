"""Prepare GRUB's i386-pc boot sectors for a contiguous core at LBA 2048."""
from pathlib import Path
import struct
import sys

boot_path, core_path, output = map(Path, sys.argv[1:])
boot = bytearray(boot_path.read_bytes())
core = bytearray(core_path.read_bytes())
core.extend(bytes(-len(core) % 512))

# GRUB include/grub/i386/pc/boot.h and grub-core/boot/i386/pc/diskboot.S.
# Refuse a changed template or an image that would exceed the BIOS partition.
if len(boot) != 512 or boot[0x5c:0x64] != (1).to_bytes(8, 'little'):
    raise ValueError('Unexpected GRUB boot sector')
if not 512 < len(core) <= 2 * 1024 * 1024:
    raise ValueError('Invalid BIOS core size')
if struct.unpack_from('<Q', core, 500)[0] != 2:
    raise ValueError('Unexpected GRUB diskboot block list')
struct.pack_into('<Q', boot, 0x5c, 2048)
struct.pack_into('<QH', core, 500, 2049, len(core) // 512 - 1)

# Leave the disk signature and protective GPT partition entry intact.
(output / 'mbr.bin').write_bytes(boot[:440])
(output / 'core.img').write_bytes(core)
