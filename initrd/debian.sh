stage="load Debian Device Mapper module"
cd /multiboot
module=lib/modules/$(uname -r)/kernel/drivers/md/dm-mod.ko
ar p md.udeb data.tar.xz | unxz | tar -xf - "./$module.xz"
unxz "$module.xz"
insmod "$module"
cd /

# list-devices cd uses ID_CDROM. Let cdrom-detect mount the ISO and set up APT.
stage="register Debian installation media"
mkdir -p /run/udev/rules.d
echo 'SUBSYSTEM=="block", KERNEL=="dm-*", ATTR{dm/name}=="multiboot", ENV{ID_CDROM}="1"' \
    > /run/udev/rules.d/99-multiboot.rules
if [ -S /run/udev/control ]; then
    udevadm control --reload
fi
