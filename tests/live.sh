#!/usr/bin/env bash
# Boot a supplied ISO and keep a screenshot for manual inspection.
set -euo pipefail
windows=false
debian=false
options=()
method=
if [[ ${1:-} == --dvd ]]; then
    [[ ${FIRMWARE:-uefi} == uefi ]] || { echo 'EFI DVD requires x86-64 UEFI.' >&2; exit 1; }
    method=d
    shift
elif [[ ${1:-} == --assisted ]]; then
    method=a
    shift
elif [[ ${1:-} == --native ]]; then
    method=n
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
cache=
if [[ -n ${TEST_USB_CACHE:-} ]]; then
    mkdir -p "$TEST_USB_CACHE"
    cache_dir=$(realpath "$TEST_USB_CACHE")
    key=$(stat -c '%n %d %i %s %y %z' "$iso" "$scripts/data.py" "$scripts/image.sh" | sha256sum)
    cache=$cache_dir/${key%% *}.img
fi
work=$(mktemp -d)
echo "Test files: $work"
cd "$work"
trap 'rm -f -- "$work/data.img" "$work/esp.img" "$work/usb.img"' EXIT
if [[ -n $cache && -f $cache ]]; then
    echo "Reusing $cache"
    cp --reflink=auto "$cache" usb.img
    "$scripts/image.sh" --refresh
else
    size=$(stat -c %s "$iso")
    truncate -s "$((size / 1048576 + 256))M" data.img
    mkfs.exfat data.img
    ln -s "$iso" live.iso
    python3 -Wignore::SyntaxWarning "$scripts/data.py" live.iso
    unlink live.iso
    "$scripts/image.sh"
    if [[ -n $cache ]]; then
        temp=$(mktemp "$cache_dir/usb.XXXXXXXX")
        cp --reflink=auto usb.img "$temp"
        mv "$temp" "$cache"
    fi
fi
echo "USB prepared in $SECONDS s"
# Send Enter at the Multiboot and distribution menus, then capture the display.
{
    sleep 12
    echo 'sendkey ret'
    if [[ -n $method ]]; then
        sleep 1
        echo "sendkey $method"
    fi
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
