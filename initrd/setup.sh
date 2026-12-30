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

stage="load Device Mapper"
[ -e /dev/mapper/control ] || modprobe dm_mod
stage="validate GRUB sector map"
capacity=$(blockdev --getsz "$device")
logical=0
while read -r start count; do
    case $start in ''|*[!0-9]*) exit 1 ;; esac
    case $count in ''|*[!0-9]*) exit 1 ;; esac
    [ "$count" -gt 0 ] && [ "$count" -le "$capacity" ] || exit 1
    [ "$start" -le "$((capacity - count))" ] || exit 1
    [ "$logical" -le "$((capacity - count))" ] || exit 1
    echo "$logical $count linear $device $start"
    logical=$((logical + count))
done < /multiboot/map > /run/multiboot.table
[ "$logical" -gt 0 ] && [ "$((logical % 4))" -eq 0 ] || exit 1
stage="create read-only Device Mapper mapping"
dmsetup create multiboot --readonly < /run/multiboot.table
stage="verify ISO mapping at /dev/mapper/multiboot"
tries=0
while [ ! -b /dev/mapper/multiboot ]; do
    [ "$tries" -lt 5 ] || exit 1
    tries=$((tries+1))
    sleep 1
done
[ "$(blockdev --getsz /dev/mapper/multiboot)" = "$logical" ] || exit 1
log "ISO mapped at /dev/mapper/multiboot ($logical sectors)"
if [ -f /multiboot/md.udeb ]; then
    mount_media
fi
