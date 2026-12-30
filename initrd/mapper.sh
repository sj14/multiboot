#!/multiboot/bin/sh
set -efu
export PATH=/multiboot/bin

device=$1
capacity=$(blockdev --getsz "$device")
node=/dev/mapper/multiboot
table=/run/multiboot.table
trap 'rm -f /run/multiboot.table' EXIT

# A byte size fits in 64 bits, hence at most 17 decimal digits in sectors.
# Reject leading zeros before shell arithmetic (octal) or dmsetup parsing.
sectors=0
while line=; read -r line; do
    start=${line%% *}
    length=${line#* }
    [ "$line" = "$start $length" ] || exit 1
    for value in "$start" "$length"; do
        case $value in ''|*[!0-9]*|0?*) exit 1 ;; esac
        [ "${#value}" -le 17 ] || exit 1
    done
    [ "$length" -gt 0 ] || exit 1
    [ "$((start + length))" -le "$capacity" ] || exit 1
    [ "$((sectors + length))" -le "$capacity" ] || exit 1
    echo "$sectors $length linear $device $start"
    sectors=$((sectors + length))
done > "$table"
[ -z "$line" ] && [ "$sectors" -gt 0 ] && [ "$((sectors % 4))" -eq 0 ] || exit 1

blockdev --setro "$device"
dmsetup create multiboot --readonly < "$table"
# dmsetup can create a separate block node when udev rules are absent.
# Compare device numbers, since two nodes can have different inodes.
minor=$(dmsetup info -c --noheadings -o minor multiboot | tr -d ' ')
if [ -b "/dev/dm-$minor" ] &&
   [ "$(stat -Lc '%t:%T' "$node")" = "$(stat -Lc '%t:%T' "/dev/dm-$minor")" ] &&
   [ "$(blockdev --getro "$node")" = 1 ] &&
   [ "$(blockdev --getsz "$node")" = "$sectors" ]; then
    echo "$sectors"
else
    dmsetup remove multiboot
    exit 1
fi
