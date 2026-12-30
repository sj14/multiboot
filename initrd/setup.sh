#!/bin/sh
set -efu
export PATH=/usr/bin:/usr/sbin:/bin:/sbin

log() {
    echo "Multiboot: $*" >&2
    echo "Multiboot: $*" >/dev/console
}

stage="initialize boot log"
trap 'status=$?; if [ "$status" -ne 0 ]; then log "Failed to $stage (exit $status)"; fi' EXIT
mkdir -p /run
exec >>/run/multiboot.log 2>&1
stage="read boot parameters"
part=
iso=
read -r cmdline < /proc/cmdline
for arg in $cmdline; do
    case $arg in
        mb.part=*) part=${arg#mb.part=} ;;
        mb.iso=*) iso=${arg#mb.iso=} ;;
        mb.debug) set -x ;;
    esac
done
case $part in ''|*[!0-9a-fA-F-]*) exit 1 ;; esac
case $iso in /isos/*.iso) ;; *) exit 1 ;; esac
case ${iso#/isos/} in *[!a-zA-Z0-9._+-]*) exit 1 ;; esac
log "Assisted boot: $iso"

link=/dev/disk/by-partuuid/$(echo "$part" | tr A-F a-f)
stage="find $link within 30 seconds"
tries=0
while [ ! -b "$link" ]; do
    [ "$tries" -lt 30 ] || exit 1
    tries=$((tries+1))
    sleep 1
done
stage="resolve $link"
device=$(readlink -f "$link")
stage="verify exFAT on $device"
fs=$(blkid -p -s TYPE -o value "$device")
[ "$fs" = exfat ] || exit 1
stage="make $device read-only"
blockdev --setro "$device"
log "Data partition: $device ($fs, read-only)"

if [ -f /multiboot/md.udeb ]; then
    stage="prepare Debian Installer"
    . /multiboot/debian.sh
    prepare_media
    log "Debian Device Mapper module loaded"
fi

if modprobe dm_mod 2>/dev/null || [ -e /dev/mapper/control ]; then
    stage="read ISO extents"
    /multiboot/exfat "$device" "$iso" > /run/multiboot.table
    stage="create read-only Device Mapper mapping"
    dmsetup create multiboot --readonly < /run/multiboot.table
else
    log "Device Mapper unavailable; trying loop device"
    stage="load loop module"
    modprobe loop
    stage="mount $device read-only"
    mkdir -p /run/multiboot
    mount -t exfat -o ro,nodev,nosuid,noexec "$device" /run/multiboot
    stage="attach ISO to loop device"
    loop=$(losetup --read-only --find --show "/run/multiboot$iso")
    mkdir -p /dev/mapper
    ln -s "$loop" /dev/mapper/multiboot
fi
stage="verify ISO mapping at /dev/mapper/multiboot"
[ -b /dev/mapper/multiboot ] || exit 1
log "ISO mapped at /dev/mapper/multiboot"
if [ -f /multiboot/md.udeb ]; then
    mount_media
fi
