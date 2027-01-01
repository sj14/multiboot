#!/usr/bin/env bash
# Boot a supplied ISO and keep a screenshot for manual inspection.
set -euo pipefail
windows=false
debian=false
options=()
dvd=false
if [[ ${1:-} == --dvd ]]; then
    [[ ${FIRMWARE:-uefi} == uefi ]] || { echo 'EFI DVD requires x86-64 UEFI.' >&2; exit 1; }
    dvd=true
    shift
fi
if [[ ${1:-} == --windows ]]; then
    [[ ${FIRMWARE:-uefi} == uefi ]] || { echo 'Windows Setup requires UEFI.' >&2; exit 1; }
    windows=true
    shift
    export MEMORY=6144
    options=(-cpu max)
elif [[ ${1:-} == --debian-netinst ]]; then
    debian=true
    shift
fi
iso=$(realpath "$1")
[[ -f $iso && $iso == *.[iI][sS][oO] ]]
scripts=$(dirname "$(realpath "$0")")
work=$(mktemp -d)
echo "Test files: $work"
cd "$work"
trap 'rm -f -- "$work/data.img" "$work/esp.img" "$work/usb.img"' EXIT
size=$(stat -c %s "$iso")
truncate -s "$((size / 1048576 + 256))M" data.img
mkfs.exfat data.img
ln -s "$iso" live.iso
python3 -Wignore::SyntaxWarning "$scripts/data.py" live.iso
unlink live.iso
"$scripts/image.sh"
# Send Enter at the Multiboot and distribution menus, then capture the display.
{
    sleep 12
    if $dvd; then
        echo 'sendkey d'
        sleep 2
    fi
    echo 'sendkey ret'
    if ! $windows; then
        sleep 12
        if [[ ${TEST_SECOND_ENTRY:-} == yes ]]; then
            echo 'sendkey down'
            sleep 1
        fi
        echo 'sendkey ret'
        if $debian; then
            # Accept the default language, country and keyboard layout.
            sleep 25
            for step in language country keyboard; do
                echo 'sendkey ret'
                sleep 5
            done
        fi
    fi
    sleep "${BOOT_SECONDS:-120}"
    echo 'screendump screen.ppm'
    echo quit
} | SERIAL=file:guest.log "$scripts/boot.sh" usb.img "${options[@]}" -monitor stdio > monitor.log
