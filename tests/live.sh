#!/usr/bin/env bash
# Boot a supplied ISO and keep a screenshot for manual inspection.
set -euo pipefail
windows=false
debian=false
options=()
if [[ ${1:-} == --debian-netinst ]]; then
    debian=true
fi
if [[ ${1:-} == --windows ]]; then
    [[ ${FIRMWARE:-uefi} == uefi ]] || { echo 'Windows Setup requires UEFI.' >&2; exit 1; }
    windows=true
    shift
    export DATA_FS=exfat MEMORY=6144
    options=(-cpu max)
fi
if $debian; then
    iso=$(realpath "$2")
else
    iso=$(realpath "$1")
fi
[[ -f $iso && $iso == *.iso ]]
scripts=$(dirname "$(realpath "$0")")
if [[ -z ${DATA_FS:-} ]]; then
    for fs in ext4 exfat; do
        DATA_FS=$fs "$scripts/live.sh" "$@"
    done
    exit 0
fi
[[ $DATA_FS == ext4 || $DATA_FS == exfat ]]
work=$(mktemp -d)
echo "$DATA_FS test files: $work"
cd "$work"
trap 'rm -f -- "$work/data.img" "$work/esp.img" "$work/usb.img"' EXIT
size=$(stat -c %s "$iso")
truncate -s "$((size / 1048576 + 256))M" data.img
if [[ $DATA_FS == ext4 ]]; then
    mkdir -p tree/isos
    cp --reflink=auto "$iso" tree/isos/live.iso
    mkfs.ext4 -q -m 0 -d tree data.img
    rm -f -- "$work/tree/isos/live.iso"
else
    mkfs.exfat data.img
    ln -s "$iso" live.iso
    python3 -Wignore::SyntaxWarning "$scripts/data.py" live.iso
    unlink live.iso
fi
"$scripts/image.sh"
# Send Enter at the Multiboot and distribution menus, then capture the display.
{
    sleep 12
    echo 'sendkey ret'
    if ! $windows; then
        sleep 12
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
