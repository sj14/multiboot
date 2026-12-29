#!/usr/bin/env bash
# Run in a new scratch directory with a populated ext4 or exFAT data.img.
set -eu
[[ ! -e usb.img && ! -e esp.img ]]
truncate -s 256M esp.img
mkfs.vfat -F32 -n MULTIBOOT esp.img
mmd -i esp.img ::EFI ::EFI/BOOT
mcopy -i esp.img "$EFI" ::EFI/BOOT/BOOTX64.EFI
mcopy -i esp.img "$BIOS/BIOS.TAR" ::BIOS.TAR
size=$(stat -c %s data.img)
truncate -s $((size + 260*1024*1024)) usb.img
type=0700
if [[ ${DATA_FS:-exfat} == ext4 ]]; then
    type=8300
fi
sgdisk -n 1:2048:+2M -t 1:ef02 -n 2:0:+256M -t 2:ef00 -n 3:0:+$((size/512)) -t 3:"$type" usb.img
dd if="$BIOS/mbr.bin" of=usb.img conv=notrunc status=none
dd if="$BIOS/core.img" of=usb.img bs=1M seek=1 conv=notrunc status=none
dd if=esp.img of=usb.img bs=1M seek=3 conv=notrunc,sparse status=none
dd if=data.img of=usb.img bs=1M seek=259 conv=notrunc,sparse status=none
