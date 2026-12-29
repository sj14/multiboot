#!/usr/bin/env bash
# Boot a supplied ISO and keep a screenshot for manual inspection.
set -euo pipefail
iso=$(realpath "$1")
[[ -f $iso && $iso == *.iso ]]
scripts=$(dirname "$(realpath "$0")")
work=$(mktemp -d)
echo "Test files: $work"
cd "$work"
size=$(stat -c %s "$iso")
truncate -s "$((size / 1048576 + 256))M" data.img
if [[ ${DATA_FS:-ext4} == ext4 ]]; then
    export DATA_FS=ext4
    mkdir -p tree/isos
    cp --reflink=auto "$iso" tree/isos/
    mkfs.ext4 -q -m 0 -d tree data.img
else
    mkfs.exfat data.img
    python3 -Wignore::SyntaxWarning "$scripts/data.py" "$iso"
fi
"$scripts/image.sh"
# Send Enter at the Multiboot and distribution menus, then capture the display.
{
    sleep 12
    echo 'sendkey ret'
    sleep 12
    echo 'sendkey ret'
    sleep "${BOOT_SECONDS:-120}"
    echo 'screendump screen.ppm'
    echo quit
} | SERIAL=file:guest.log "$scripts/boot.sh" usb.img -monitor stdio > monitor.log
