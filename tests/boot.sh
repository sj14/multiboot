#!/usr/bin/env bash
# Use a USB snapshot and fresh firmware state unless the test overrides them.
set -eu
firmware=()
case ${FIRMWARE:-uefi} in
  uefi) firmware=(
    -drive "if=pflash,format=raw,readonly=on,file=$OVMF/OVMF_CODE.fd"
    -drive "if=pflash,format=raw,${OVMF_VARS_DRIVE:-snapshot=on,file=$OVMF/OVMF_VARS.fd}"
  ) ;;
  bios) ;; # QEMU defaults to SeaBIOS.
  *) echo "Expected FIRMWARE=uefi or bios" >&2; exit 1 ;;
esac
usb=()
if [[ $1 != --no-usb ]]; then
  usb=(
    -device qemu-xhci -device usb-storage,removable=on,drive=stick,bootindex=1
    -drive "if=none,id=stick,format=raw,snapshot=on,file=$1"
  )
fi
exec qemu-system-x86_64 -nodefaults -vga std -machine q35,accel="${ACCEL:-kvm:tcg}" -m "${MEMORY:-4096}" -smp 2 \
  "${firmware[@]}" \
  "${usb[@]}" \
  -nic none -serial "${SERIAL:-stdio}" -display none -no-reboot "${@:2}"
