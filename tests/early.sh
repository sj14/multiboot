#!/usr/bin/env bash
# VM only. Build a disposable EFI loader for trusted, original ISOs.
set -euo pipefail
repo=$(dirname "$(dirname "$(realpath "$0")")")
images=()
dynamic=false
if [[ ${1:-} == --dynamic ]]; then
    dynamic=true
    shift
    options=()
    if [[ ${1:-} == --debian-netinst ]]; then
        options=(--debian-netinst)
        shift
    fi
    for path in "$@"; do
        images+=("$(realpath "$path")")
    done
    [[ ${#images[@]} -gt 0 ]]
    config=$repo/tests/dynamic.cfg
else
    iso=$(realpath "$1")
    images=("$iso")
    config=$repo/grub.cfg
    options=(--dvd)
fi
work=$(mktemp -d)
echo "Experiment: $work"
cd "$work"
trap 'rm -f -- "$work/original.img" "$work/modloop"' EXIT
mkdir -p supplement/multiboot
if $dynamic; then
    install -m755 "$TEST_READ_INIT" supplement/multiboot/read-init
    if [[ ${TEST_OVERLAY:-} == auto || ${TEST_OVERLAY:-} == combined ]]; then
        sed "/set mb_identify=yes/a\\    set auto_overlay=$TEST_OVERLAY" "$config" > overlay.cfg
        config=$work/overlay.cfg
    elif [[ -n ${TEST_OVERLAY:-} ]]; then
        [[ $TEST_OVERLAY =~ ^/[a-zA-Z0-9._/-]+$ ]]
        sed "s|/images/pxeboot/initrd.img|$TEST_OVERLAY|g" "$config" > overlay.cfg
        config=$work/overlay.cfg
    fi
else
    archive=${2#/}
    bsdtar -xOf "$iso" "$archive" > original.img
    # Debian and Ubuntu may prepend one or more uncompressed microcode archives.
    python3 "$repo/tests/skip-microcode.py" original.img | bsdtar -xf - -C supplement init
    mv supplement/init supplement/init.original
    if [[ -n ${3:-} ]]; then
        bsdtar -xOf "$iso" "${3#/}" > modloop
        unsquashfs -cat modloop 'modules/[0-9]*/kernel/drivers/md/dm-mod.ko' > supplement/multiboot/dm-mod.ko
        test -s supplement/multiboot/dm-mod.ko
    fi
fi
install -m755 "$repo/tests/early-init" supplement/init
(
    cd supplement
    find . -mindepth 1 | sort | cpio --quiet --owner=0:0 -o -H newc
) > early.cpio
"$TEST_GRUB/bin/grub-mkstandalone" -O x86_64-efi --locales= --fonts=unicode --themes= \
    --modules='part_gpt fat exfat iso9660 loopback normal regexp linux configfile mbconfig udf serial squash4' \
    -o BOOTX64.EFI "boot/grub/grub.cfg=$config" \
    "multiboot.cpio=$TEST_INITRDS/multiboot.cpio" dvd.cpio=early.cpio
cp "$(dirname "$EFI")"/{BOOTIA32,BOOTAA64}.EFI .
sha256sum BOOTX64.EFI
for iso in "${images[@]}"; do
    echo "Booting $iso"
    EFI=$work/BOOTX64.EFI "$repo/tests/live.sh" "${options[@]}" "$iso" | tee boot.log
    guest=$(awk '/^Test files: / {print $3}' boot.log)
    grep -aoF 'Multiboot: early init PID 1' "$guest/guest.log"
    grep -aoF 'before original init' "$guest/guest.log"
    if [[ -n ${EXPECTED_MODULE:-} ]]; then
        grep -aoF "Multiboot: module source newc:multiboot/$EXPECTED_MODULE:" "$guest/guest.log"
    fi
    if $dynamic; then
        route=$(sed -n 's/.*Multiboot: expected initrd \([[:graph:]]*\) .*/\1/p' "$guest/guest.log")
        if [[ ${TEST_OVERLAY:-} == combined && $route =~ ^[0-9a-f]{64}$ ]]; then
            [[ -z ${EXPECTED_OVERLAY:-} ]]
        elif [[ ${TEST_OVERLAY:-} == auto || ${TEST_OVERLAY:-} == combined ]]; then
            selected=$(sed -nE 's/.*Multiboot: expected initrd (overlay|checked) (\/[[:graph:]]*).*/\2/p' "$guest/guest.log")
            [[ -n $selected ]]
            grep -aoF "Multiboot: detected overlay $selected" "$guest/guest.log"
            grep -aoF "Multiboot: /run/iso$selected at offset" "$guest/guest.log"
            if [[ -n ${EXPECTED_OVERLAY:-} ]]; then
                [[ $selected == "$EXPECTED_OVERLAY" ]]
            fi
        elif [[ -n ${TEST_OVERLAY:-} ]]; then
            grep -aoF "Multiboot: expected initrd overlay $TEST_OVERLAY" "$guest/guest.log"
        fi
        grep -aoE 'Multiboot: expected initrd ([0-9a-f]{64} [1-9][0-9]*|overlay|checked)' "$guest/guest.log"
        grep -aoE 'Multiboot: /run/iso/[[:print:]]+' "$guest/guest.log"
    fi
    grep -aoF 'Multiboot: restoring /init' "$guest/guest.log"
    echo "Inspect $guest/screen.ppm to verify the distribution booted."
done
