#!/sh
set -eu
/busybox mount -t devtmpfs devtmpfs /dev
exec >/dev/console 2>&1
/busybox mount -t proc proc /proc
/busybox mount -t sysfs sysfs /sys
if [ -f /multiboot/args ]; then
    test "$(/busybox cat /sys/firmware/efi/fw_platform_size)" = 64
    test -b /dev/mapper/multiboot
elif [ "$(/busybox uname -m)" = x86_64 ]; then
    test "$(/busybox cat /sys/firmware/efi/fw_platform_size)" = 32
fi
if [ ! -f /multiboot/args ]; then
    . /modules.sh

    # Stand in for udev and initramfs-tools on the single-disk test VM.
    while [ ! -b /dev/sda3 ]; do /busybox sleep 1; done
    uuid=$(/multiboot/bin/blkid -p -s PART_ENTRY_UUID -o value /dev/sda3)
    /busybox mkdir -p /dev/disk/by-partuuid
    /busybox ln -s /dev/sda3 "/dev/disk/by-partuuid/$uuid"
    . /scripts/init-premount/ORDER
fi

test "$(/multiboot/bin/blockdev --getro /dev/sda3)" = 1
test "$(/multiboot/bin/blockdev --getro /dev/mapper/multiboot)" = 1
/busybox sha256sum /dev/mapper/multiboot
exec /sh
