# Both launchers provide Bash with errexit, nounset, pipefail, EFI and BIOS.
fail() {
    echo "$*" >&2
    exit 1
}

usage='Usage: multiboot install /dev/sdX [exfat|ext4] OR multiboot update /dev/sdX'
case ${1:-} in
    install) [[ $# == 2 || $# == 3 ]] || fail "$usage" ;;
    update) [[ $# == 2 ]] || fail "$usage" ;;
    *) fail "$usage" ;;
esac
fs=${3-exfat}
[[ $fs == ext4 || $fs == exfat ]] || fail "$usage"
partition_type() {
    case $1 in
        ext4) echo 0fc63daf-8483-4772-8e79-3d69d8477de4 ;;
        exfat) echo ebd0a0a2-b9e5-4433-87c0-68b6b72699c7 ;;
        *) fail 'Unsupported data filesystem.' ;;
    esac
}
[[ $EUID == 0 ]] || fail 'Run as root.'
[[ -f $EFI && -r $EFI && -s $EFI ]] || fail 'Missing or unreadable BOOTX64.EFI.'
for file in mbr.bin core.img BIOS.TAR; do
    [[ -f $BIOS/$file && -r $BIOS/$file && -s $BIOS/$file ]] || fail "Missing BIOS file: $file"
done
[[ $(stat -c %s "$BIOS/mbr.bin") == 440 ]] || fail 'Invalid MBR code size.'
[[ $(stat -c %s "$BIOS/core.img") -le 2097152 ]] || fail 'BIOS image too large.'
disk=$2
[[ $disk =~ ^/dev/sd[a-z]+$ && -b $disk ]] || fail 'Expected a whole /dev/sdX USB disk.'
bios_partition=${disk}1
esp=${disk}2
data=${disk}3
identity=$(lsblk -dnro MAJ:MIN,DISK-SEQ "$disk")
[[ $identity =~ ^[0-9]+:[0-9]+[[:space:]][0-9]+$ ]] || fail 'Cannot identify this disk reliably.'
check_disk() {
    [[ $(lsblk -dnro MAJ:MIN,DISK-SEQ "$disk") == "$identity" ]] || fail 'Drive changed.'
    [[ $(lsblk -dnro TYPE,TRAN,RM,RO "$disk") == 'disk usb 1 0' ]] || fail 'Expected writable removable USB storage.'
    [[ $(lsblk -bdnro SIZE "$disk") -ge 1073741824 ]] || fail 'Minimum size: 1 GiB.'
    local devices
    devices=$(lsblk -nrpo NAME,TYPE,MOUNTPOINTS "$disk")
    while read -r name type mountpoint; do
        [[ ($type == disk || $type == part) && -z $mountpoint ]] || fail "Mounted or in use: $name"
        local holders
        holders=$(ls -A "/sys/class/block/${name##*/}/holders")
        [[ -z $holders ]] || fail "Active holders: $name"
    done <<< "$devices"
}
check_disk
[[ $(blockdev --getss "$disk") == 512 ]] || fail 'BIOS boot requires 512-byte logical sectors.'
lsblk -d -o PATH,MODEL,SIZE,SERIAL "$disk"
if [[ $1 == install ]]; then
    echo "All data on $disk will be erased. Type ERASE $disk to confirm:"
    read -r confirmation </dev/tty
    [[ $confirmation == "ERASE $disk" ]] || fail 'Cancelled.'
    check_disk
    sfdisk --lock=yes --wipe always --wipe-partitions always "$disk" <<LAYOUT
label: gpt
start=2048, size=2MiB, type=21686148-6449-6e6f-744e-656564454649, name=MultibootBIOS
size=256MiB, type=U, name=MultibootEFI
type=$(partition_type "$fs"), name=MultibootData
LAYOUT
    udevadm settle
    check_disk
    mkfs.vfat -F 32 -n MULTIBOOT "$esp"
    check_disk
    if [[ $fs == ext4 ]]; then
        mkfs.ext4 -m 0 -L MBDATA "$data"
    else
        mkfs.exfat -L MBDATA "$data"
    fi
    dir=$(mktemp -d)
    trap 'mountpoint -q "$dir" && umount "$dir"; rmdir "$dir"' EXIT
    mount -t "$fs" -o nodev,nosuid,noexec "$data" "$dir"
    mkdir "$dir/isos"
    if [[ $fs == ext4 ]]; then
        chmod 1777 "$dir" "$dir/isos"
    fi
    umount "$dir"
    check_disk
    mmd -i "$esp" ::EFI ::EFI/BOOT
fi
check_disk
# Probe the disk directly; udev properties can lag behind formatting.
[[ $(blkid -p -s PTTYPE -o value "$disk") == gpt ]] || fail 'Expected GPT.'
sfdisk --verify "$disk"
[[ $(lsblk -nrpo NAME "$disk") == "$(printf '%s\n' "$disk" "$bios_partition" "$esp" "$data")" ]] || fail 'Expected BIOS, EFI and data partitions. Back up older drives and reinstall.'
[[ $(<"/sys/class/block/${bios_partition##*/}/start") == 2048 ]] || fail 'Unexpected BIOS start sector.'
[[ $(blockdev --getsize64 "$bios_partition") == 2097152 ]] || fail 'Unexpected BIOS partition size.'
[[ $(blockdev --getsize64 "$esp") == 268435456 ]] || fail 'Unexpected EFI partition size.'
check_type() {
    local type
    type=$(sfdisk --part-type "$disk" "$1")
    [[ ${type,,} == "$2" ]] || fail "Unexpected partition type: $disk$1"
}
check_type 1 21686148-6449-6e6f-744e-656564454649
check_type 2 c12a7328-f81f-11d2-ba4b-00a0c93ec93b
[[ $(blkid -p -s TYPE -o value "$esp") == vfat && $(blkid -p -s LABEL -o value "$esp") == MULTIBOOT ]] || fail 'Unexpected EFI filesystem.'
fs=$(blkid -p -s TYPE -o value "$data")
type_id=$(partition_type "$fs")
check_type 3 "$type_id"
[[ $(blkid -p -s LABEL -o value "$data") == MBDATA ]] || fail 'Unexpected data label.'
boot=::EFI/BOOT/BOOTX64.EFI
if [[ $1 == update ]]; then
    mdir -i "$esp" "$boot" >/dev/null
    mdir -i "$esp" ::BIOS.TAR >/dev/null
fi
check_disk
mcopy -o -i "$esp" "$EFI" ::EFI/BOOT/NEW.EFI
mtype -i "$esp" ::EFI/BOOT/NEW.EFI | cmp - "$EFI"
mcopy -o -i "$esp" "$BIOS/BIOS.TAR" ::NEW.TAR
mtype -i "$esp" ::NEW.TAR | cmp - "$BIOS/BIOS.TAR"
mren -o -i "$esp" ::EFI/BOOT/NEW.EFI "$boot"
mren -o -i "$esp" ::NEW.TAR ::BIOS.TAR
sync "$esp"
check_disk
dd if="$BIOS/core.img" of="$bios_partition" conv=notrunc,fsync status=none
cmp -n "$(stat -c %s "$BIOS/core.img")" "$BIOS/core.img" "$bios_partition"
check_disk
dd if="$BIOS/mbr.bin" of="$disk" bs=440 count=1 conv=notrunc,fsync status=none
cmp -n 440 "$BIOS/mbr.bin" "$disk"
echo 'Done. Copy trusted images into /isos/ on MBDATA.'
