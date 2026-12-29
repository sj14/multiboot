#!/usr/bin/env bash
# Run in a new scratch directory with a populated ext4 or exFAT data.img.
set -eu
[[ ! -e usb.img && ! -e esp.img ]]
truncate -s 256M esp.img
mkfs.vfat -F32 -n MULTIBOOT esp.img
mmd -i esp.img ::EFI ::EFI/BOOT
mcopy -i esp.img "$EFI" ::EFI/BOOT/BOOTX64.EFI
size=$(stat -c %s data.img)
truncate -s $((size + 258*1024*1024)) usb.img
type=0700
if [[ ${DATA_FS:-exfat} == ext4 ]]; then
    type=8300
fi
sgdisk -n 1:2048:+256M -t 1:ef00 -n 2:0:+$((size/512)) -t 2:"$type" usb.img
dd if=esp.img of=usb.img bs=1M seek=1 conv=notrunc,sparse status=none
dd if=data.img of=usb.img bs=1M seek=257 conv=notrunc,sparse status=none
