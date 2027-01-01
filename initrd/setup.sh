#!/multiboot/bin/sh
set -efu
export PATH=/multiboot/bin:/usr/bin:/usr/sbin:/bin:/sbin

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
if [ -f /multiboot/args ]; then
    read -r cmdline < /multiboot/args
else
    read -r cmdline < /proc/cmdline
fi
for arg in $cmdline; do
    case $arg in
        mb.part=*) part=${arg#mb.part=} ;;
        mb.iso=*) iso=${arg#mb.iso=} ;;
        mb.debug) set -x ;;
    esac
done
case $part in ''|*[!0-9a-fA-F-]*) exit 1 ;; esac
case $iso in /isos/*.[iI][sS][oO]) ;; *) exit 1 ;; esac
case $iso in
    *//*|*/./*|*/../*|*[!a-zA-Z0-9._+/-]*) exit 1 ;;
esac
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
log "Data partition: $device ($fs)"

if [ -f /multiboot/md.udeb ]; then
    stage="prepare Debian Installer"
    . /multiboot/debian.sh
    log "Debian Device Mapper module loaded"
fi

stage="load Device Mapper"
[ -e /dev/mapper/control ] || modprobe dm_mod
stage="create and verify read-only ISO mapping"
logical=$(/multiboot/mapper "$device" < /multiboot/map)
log "ISO mapped at /dev/mapper/multiboot ($logical sectors)"
