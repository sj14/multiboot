#!/usr/bin/env bash
# VM only. Build a disposable EFI loader for one trusted, original ISO.
set -euo pipefail
repo=$(dirname "$(dirname "$(realpath "$0")")")
iso=$(realpath "$1")
archive=${2#/}
work=$(mktemp -d)
echo "Experiment: $work"
cd "$work"
trap 'rm -f -- "$work/original.img" "$work/modloop"' EXIT
mkdir supplement
bsdtar -xOf "$iso" "$archive" > original.img
# Debian and Ubuntu may prepend one or more uncompressed microcode archives.
python3 "$repo/tests/skip-microcode.py" original.img | bsdtar -xf - -C supplement init
mv supplement/init supplement/init.original
install -m755 "$repo/tests/early-init" supplement/init
# Let 10-dm.rules recognize a mapping created before udev's initial scan.
mkdir -p supplement/etc/udev/rules.d
echo 'ACTION=="add", SUBSYSTEM=="block", KERNEL=="dm-*", ATTR{dm/name}=="multiboot", ENV{DM_UDEV_PRIMARY_SOURCE_FLAG}="1"' \
    > supplement/etc/udev/rules.d/09-multiboot.rules
if [[ -n ${3:-} ]]; then
    bsdtar -xOf "$iso" "${3#/}" > modloop
    mkdir supplement/multiboot
    unsquashfs -cat modloop 'modules/[0-9]*/kernel/drivers/md/dm-mod.ko' > supplement/multiboot/dm-mod.ko
    test -s supplement/multiboot/dm-mod.ko
fi
(
    cd supplement
    find . -mindepth 1 | sort | cpio --quiet --owner=0:0 -o -H newc
) > early.cpio
"$TEST_GRUB/bin/grub-mkstandalone" -O x86_64-efi --locales= --fonts=unicode --themes= \
    --modules='part_gpt fat exfat iso9660 loopback normal regexp linux configfile mbconfig udf serial' \
    -o BOOTX64.EFI "boot/grub/grub.cfg=$repo/grub.cfg" \
    "multiboot.cpio=$TEST_INITRDS/multiboot.cpio" dvd.cpio=early.cpio
cp "$(dirname "$EFI")"/{BOOTIA32,BOOTAA64}.EFI .
EFI=$work/BOOTX64.EFI "$repo/tests/live.sh" --dvd "$iso" | tee boot.log
guest=$(awk '/^Test files: / {print $3}' boot.log)
grep -aF 'Multiboot: early init PID 1' "$guest/guest.log"
grep -aF 'before original init' "$guest/guest.log"
echo "Inspect $guest/screen.ppm to verify the distribution booted."
