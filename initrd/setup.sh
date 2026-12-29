#!/bin/sh
set -eu
set -f
export PATH=/usr/bin:/usr/sbin:/bin:/sbin
read -r cmdline < /proc/cmdline
for arg in $cmdline; do
    case $arg in
        mb.part=*) part=${arg#mb.part=} ;;
        mb.iso=*) iso=${arg#mb.iso=} ;;
    esac
done
case $part in ''|*[!0-9a-fA-F-]*) exit 1 ;; esac
case $iso in /isos/*.iso) ;; *) exit 1 ;; esac
case ${iso#/isos/} in *[!a-zA-Z0-9._+-]*) exit 1 ;; esac
link=/dev/disk/by-partuuid/$(echo "$part" | tr A-F a-f)
tries=0
while [ ! -b "$link" ]; do
    tries=$((tries+1))
    [ "$tries" -le 30 ] || exit 1
    sleep 1
done
device=$(readlink -f "$link")
fs=$(blkid -p -s TYPE -o value "$device")
echo "Multiboot: $device $fs $iso" >/dev/console
case $fs in ext4|exfat) ;; *) exit 1 ;; esac
blockdev --setro "$device"
if [ "$fs" = ext4 ] && modprobe ext4 2>/dev/null; then
    modprobe loop
    mkdir -p /run/multiboot
    mount -t ext4 -o ro,noload,nodev,nosuid,noexec "$device" /run/multiboot
    losetup --read-only --find --show "/run/multiboot$iso"
else
    modprobe dm_mod || [ -e /dev/mapper/control ]
    set -- "$device" "$iso"
    if [ "$fs" = ext4 ]; then
        # A sparse tmpfs file supplies zero sectors without requiring dm-zero.
        modprobe loop
        truncate -s "$(blockdev --getsize64 "$device")" /run/multiboot.zeros
        zeros=$(losetup --read-only --find --show /run/multiboot.zeros)
        set -- "$@" "$zeros"
    fi
    /multiboot/"$fs" "$@" > /run/multiboot.table
    dmsetup create multiboot --readonly < /run/multiboot.table
fi
