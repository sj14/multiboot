#!/usr/bin/env bash
# From the repository root with Nix boot assets in installer/internal/installer/boot.
set -euo pipefail
work=$(mktemp -d)
image="$work/usb.img"
disk=
detach() {
    local attempt output
    # macOS may still be remounting partitions after a raw disk write.
    for attempt in 1 2 3 4 5; do
        if output=$(sudo hdiutil detach "$disk" 2>&1); then
            echo "$output"
            disk=
            return 0
        fi
        echo "$output" >&2
        if [[ "$output" != *"Resource busy"* || "$attempt" == 5 ]]; then
            return 1
        fi
        sleep 1
    done
}
cleanup() {
    if [[ -n "$disk" ]]; then
        detach || return 1
    fi
    rm -f -- "$work/installer.test" "$work/usb.img"
    if [[ -d "$work/data" ]]; then rmdir "$work/data"; fi
    rmdir "$work"
}
trap cleanup EXIT

go -C installer test -c -tags bootassets,imagetest -o "$work/installer.test" ./internal/installer
mkfile -n 1g "$image"
printf 'multiboot-disposable-image' | dd of="$image" conv=notrunc

attach() {
    local node
    mkdir -p "$work/data"
    # hdiutil can list a partition before the whole disk.
    node=$(sudo hdiutil attach -nomount -imagekey diskimage-class=CRawDiskImage "$image" |
        awk '$1 ~ /^\/dev\/disk[0-9]+$/ { print $1 }')
    if ! [[ "$node" =~ ^/dev/disk[0-9]+$ ]]; then
        echo "Expected one whole disk from hdiutil, got: $node" >&2
        exit 1
    fi
    disk=$node
    diskutil list "$disk"
}
run() {
    echo "Testing $1 on $disk"
    sudo env MULTIBOOT_TEST_DISK="$disk" MULTIBOOT_TEST_IMAGE="$image" MULTIBOOT_TEST_ACTION="$1" \
        "$work/installer.test" -test.v -test.run '^TestMacInstall$'
}

attach
run install
detach
attach
sudo diskutil mount -mountPoint "$work/data" "${disk}s3"
sentinel="$work/data/isos/preserve.txt"
echo 'keep me' | sudo tee "$sentinel"
exec 3< "$sentinel"
run busy
exec 3<&-
run update
detach
attach
sudo diskutil mount -mountPoint "$work/data" "${disk}s3"
if [[ "$(cat "$sentinel")" != 'keep me' ]]; then
    echo 'Update lost the exFAT test file' >&2
    exit 1
fi
detach
if [[ $# -eq 1 ]]; then
    cp -n "$image" "$1"
fi
