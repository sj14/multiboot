if [ ! -e /sys/class/misc/device-mapper ]; then
    cd /disktrove
    module=lib/modules/$(uname -r)/kernel/drivers/md/dm-mod.ko
    ar p md.udeb data.tar.xz | unxz | tar -xf - "./$module.xz"
    unxz "$module.xz"
    insmod "$module"
fi

[ -d /lib/debian-installer ] || exit 0

# list-devices cd uses ID_CDROM. Let cdrom-detect mount the ISO and set up APT.
# The installer mounts a fresh /run before starting udev.
mkdir -p /etc/udev/rules.d
echo 'SUBSYSTEM=="block", KERNEL=="dm-*", ATTR{dm/name}=="disktrove", ENV{ID_CDROM}="1"' \
    > /etc/udev/rules.d/99-disktrove.rules
