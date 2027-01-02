if [ ! -e /sys/class/misc/device-mapper ]; then
    stage="load Debian Device Mapper module"
    cd /multiboot
    module=lib/modules/$(uname -r)/kernel/drivers/md/dm-mod.ko
    ar p md.udeb data.tar.xz | unxz | tar -xf - "./$module.xz"
    unxz "$module.xz"
    insmod "$module"
    cd /
fi

[ -d /lib/debian-installer ] || return 0

# list-devices cd uses ID_CDROM. Let cdrom-detect mount the ISO and set up APT.
stage="register Debian installation media"
# The installer's /init mounts a fresh /run before starting udev.
rules=/etc/udev/rules.d
if [ -S /run/udev/control ]; then
    rules=/run/udev/rules.d
fi
mkdir -p "$rules"
echo 'SUBSYSTEM=="block", KERNEL=="dm-*", ATTR{dm/name}=="multiboot", ENV{ID_CDROM}="1"' \
    > "$rules/99-multiboot.rules"
if [ -S /run/udev/control ]; then
    udevadm control --reload
fi
