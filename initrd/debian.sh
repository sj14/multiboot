prepare_media() {
    # Keep the installer's package database and system libraries untouched.
    cd /multiboot
    for package in md dm lib; do
        stage="unpack Debian $package.udeb"
        ar p "$package.udeb" data.tar.xz | unxz | tar -xf -
    done
    stage="load Debian Device Mapper module"
    module=lib/modules/$(uname -r)/kernel/drivers/md/dm-mod.ko
    unxz "$module.xz"
    insmod "$module"
    export LD_LIBRARY_PATH=/multiboot/usr/lib/x86_64-linux-gnu
    PATH=/multiboot/usr/sbin:$PATH
    cd /
}

mount_media() {
    # cdrom-detect accepts an existing mount but does not scan mapper devices.
    stage="mount Debian installation media at /cdrom"
    mkdir -p /cdrom
    mount -t iso9660 -o ro /dev/mapper/multiboot /cdrom
    log "Debian installation media mounted at /cdrom"
}
