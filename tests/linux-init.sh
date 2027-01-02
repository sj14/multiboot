#!/sh
set -eu
/busybox mount -t devtmpfs devtmpfs /dev
exec >/dev/console 2>&1
/busybox mount -t proc proc /proc
/busybox mount -t sysfs sysfs /sys
if [ -f /disktrove/args ]; then
    test "$(/busybox cat /sys/firmware/efi/fw_platform_size)" = 64
elif [ "$(/busybox uname -m)" = x86_64 ]; then
    test "$(/busybox cat /sys/firmware/efi/fw_platform_size)" = 32
fi
test "$(/disktrove/bin/blockdev --getro /dev/sda3)" = 1
test "$(/disktrove/bin/blockdev --getro /dev/mapper/disktrove)" = 1
/busybox sha256sum /dev/mapper/disktrove
exec /sh
