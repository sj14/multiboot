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
if [ -f /multiboot/md.udeb ]; then
    # Keep the installer's package database and system libraries untouched.
    cd /multiboot
    for package in md loop dm lib; do
        ar p "$package.udeb" data.tar.xz | unxz | tar -xf -
    done
    drivers=lib/modules/$(uname -r)/kernel/drivers
    unxz "$drivers/md/dm-mod.ko.xz"
    insmod "$drivers/md/dm-mod.ko"
    if [ "$fs" = ext4 ]; then
        unxz "$drivers/block/loop.ko.xz"
        insmod "$drivers/block/loop.ko"
    fi
    export LD_LIBRARY_PATH=/multiboot/usr/lib/x86_64-linux-gnu
    PATH=/multiboot:/multiboot/usr/sbin:$PATH
    cd /
fi
if ! modprobe dm_mod 2>/dev/null && [ ! -e /dev/mapper/control ]; then
    modprobe loop
    mkdir -p /run/multiboot
    mount -t "$fs" -o ro,nodev,nosuid,noexec "$device" /run/multiboot
    loop=$(losetup --read-only --find --show "/run/multiboot$iso")
    mkdir -p /dev/mapper
    ln -s "$loop" /dev/mapper/multiboot
else
    set -- "$device" "$iso"
    if [ "$fs" = ext4 ]; then
        # A sparse tmpfs file supplies zero sectors without requiring dm-zero.
        [ -d /sys/module/loop ] || modprobe loop
        sectors=$(blockdev --getsz "$device")
        dd if=/dev/zero of=/run/multiboot.zeros bs=512 count=1 seek="$((sectors - 1))"
        zeros=$(losetup --read-only --find --show /run/multiboot.zeros)
        [ "$(blockdev --getsz "$zeros")" = "$sectors" ] || exit 1
        set -- "$@" "$zeros"
    fi
    /multiboot/"$fs" "$@" > /run/multiboot.table
    dmsetup create multiboot --readonly < /run/multiboot.table
fi
if [ -f /multiboot/md.udeb ]; then
    mkdir -p /cdrom
    # cdrom-detect accepts an existing mount but does not scan mapper devices.
    mount -t iso9660 -o ro /dev/mapper/multiboot /cdrom
    echo "Multiboot: mounted Debian installation media" >/dev/console
fi
