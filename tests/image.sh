#!/usr/bin/env bash
# Run in a new scratch directory with a populated exFAT data.img.
set -eu
[[ ! -e esp.img ]]
if [[ ${1:-} == --refresh ]]; then
    [[ -f usb.img ]]
else
    [[ ! -e usb.img ]]
fi
truncate -s 128M esp.img
mkfs.vfat -F32 -n MULTIBOOT esp.img
mmd -i esp.img ::EFI ::EFI/BOOT
mcopy -i esp.img "$EFI" ::EFI/BOOT/BOOTX64.EFI
mcopy -i esp.img "$(dirname "$EFI")/BOOTIA32.EFI" ::EFI/BOOT/BOOTIA32.EFI
mcopy -i esp.img "$(dirname "$EFI")/BOOTAA64.EFI" ::EFI/BOOT/BOOTAA64.EFI
mcopy -i esp.img "$BIOS/BIOS.TAR" ::BIOS.TAR
if [[ ${1:-} == --debian-install ]]; then
    mcopy -i esp.img "$(dirname "$0")/preseed.cfg" ::preseed.cfg
fi
if [[ ${1:-} != --refresh ]]; then
    size=$(stat -c %s data.img)
    truncate -s $((size + 132*1024*1024)) usb.img
    sgdisk -n 1:2048:+2M -t 1:ef02 -n 2:0:+128M -t 2:ef00 -n 3:0:+$((size/512)) -t 3:0700 usb.img
    dd if=data.img of=usb.img bs=1M seek=131 conv=notrunc,sparse status=none
fi
dd if="$BIOS/mbr.bin" of=usb.img conv=notrunc status=none
dd if="$BIOS/core.img" of=usb.img bs=1M seek=1 conv=notrunc status=none
dd if=esp.img of=usb.img bs=1M seek=3 conv=notrunc status=none
