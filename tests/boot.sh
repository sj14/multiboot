#!/usr/bin/env bash
# Use a USB snapshot and fresh firmware state unless the test overrides them.
set -eu
firmware=()
qemu=(qemu-system-x86_64 -vga std -machine q35,accel="${ACCEL:-kvm:tcg}")
case ${FIRMWARE:-uefi} in
  arm64)
    qemu=(qemu-system-aarch64 -machine virt -cpu max)
    firmware=(
      -drive "if=pflash,format=raw,readonly=on,file=$AAVMF/AAVMF_CODE.fd"
      -drive "if=pflash,format=raw,snapshot=on,file=$AAVMF/AAVMF_VARS.fd"
    ) ;;
  ia32) firmware=(
    -drive "if=pflash,format=raw,readonly=on,file=$IA32_OVMF/edk2-i386-code.fd"
    -drive "if=pflash,format=raw,snapshot=on,file=$IA32_OVMF/edk2-i386-vars.fd"
  ) ;;
  uefi) firmware=(
    -drive "if=pflash,format=raw,readonly=on,file=$OVMF/OVMF_CODE.fd"
    -drive "if=pflash,format=raw,${OVMF_VARS_DRIVE:-snapshot=on,file=$OVMF/OVMF_VARS.fd}"
  ) ;;
  bios) ;; # QEMU defaults to SeaBIOS.
  *) echo "Expected FIRMWARE=uefi, ia32, arm64 or bios" >&2; exit 1 ;;
esac
usb=()
if [[ $1 != --no-usb ]]; then
  usb=(
    -device qemu-xhci -device usb-storage,removable=on,drive=stick,bootindex=1
    -drive "if=none,id=stick,format=raw,snapshot=on,file=$1"
  )
fi
exec "${qemu[@]}" -nodefaults -m "${MEMORY:-4096}" -smp 2 \
  "${firmware[@]}" \
  "${usb[@]}" \
  -nic none -serial "${SERIAL:-stdio}" -display none -no-reboot "${@:2}"
