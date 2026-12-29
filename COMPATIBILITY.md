# Compatibility

Tests use QEMU x86-64, OVMF, a single emulated USB drive, no network and no internal disk. A successful test means the live environment or installer started. It does not cover installation to disk, persistence, real hardware or other versions.

| Image | ext4 | exFAT | Boot method |
| --- | --- | --- | --- |
| Ubuntu 26.04.1 LTS Live Server amd64 | Installer language selection | Installer language selection | Native on ext4; Ubuntu extension on exFAT |
| Ubuntu 24.04.5 LTS Live Server amd64 | Installer language selection | Installer language selection | Native on ext4; Ubuntu extension on exFAT |
| Debian Live 13.8.0 Standard amd64 | Live shell | Live shell | `loopback.cfg` |
| Arch Linux 2026.12.01 x86_64 | Live root shell | Live root shell | `loopback.cfg` |
| NixOS Minimal 27.05pre1153835.c4761e97a7a1 | Live shell | Live shell | NixOS extension on both |

## Checksums (SHA-256)

```text
cc8a95cde20f6ced61a322420de00f10cc3c90ced545daa46cb9c1a117f1d927  ubuntu-26.04.1-live-server-amd64.iso
f8afaefe7db7f33017f6b510526f565867b4482977c68e8b2d3b6471f274f468  archlinux-2026.12.01-x86_64.iso
becf3421eb08a4f1aa53787cb0a300534796947922a1cb088772341119e6b293  nixos-minimal-27.05pre1153835.c4761e97a7a1-x86_64-linux.iso
fc9822eea307a45ad3ff0ab4649c977658710c681cadbf2ae5efef4347c67394  debian-live-13.8.0-amd64-standard.iso
97f3d7ffb032c3eb3b23d2c8be9cc76e60c2c1f2c0146ba5ba9fe01cafae0fd8  ubuntu-24.04.5-live-server-amd64.iso
```

## How the boot method is selected

[GRUB](profiles/linux.cfg) inspects the data filesystem and the selected ISO before starting Linux. The filename is used to locate the file, not to determine its distribution. The extension requires a GPT partition UUID and a filename containing only ASCII letters, digits, dots, underscores, plus or minus signs, ending in `.iso`.

- **Native:** use the ISO's `boot/grub/loopback.cfg` and pass `iso_path`. For NixOS media lacking that file, try `EFI/BOOT/grub.cfg`. If neither recognized configuration exists, display an unsupported message. A configuration can still fail after kernel handoff.
- **Ubuntu:** match the two tested server volume labels, `/casper/vmlinuz` and `/casper/initrd` on exFAT only. Both native exFAT boots stopped with `Could not find the ISO`. Ubuntu 24.04.5's `scripts/casper-helpers` explicitly excludes exFAT from its ISO search. The extension replaces the `20iso_scan` hook in memory and points Casper at `/dev/mapper/multiboot`.
- **NixOS:** match the tested volume label, kernel and initrd paths and [GRUB configuration checksum](profiles/nixos.sha256). The profile uses the default kernel and exact Nix store path for `init`. The native initrd timed out looking for `nixos-minimal-27.05-x86_64` on both filesystems. The extension starts a systemd service to expose the ISO as a block device with its original label. A new NixOS build can require a new profile.

These checks select a boot method. Verify the whole ISO separately before copying. The native menu remains accessible by pressing Esc during the three-second prompt. After Linux takes over, returning to GRUB requires a reboot.

## What the extension does

GRUB loads the ISO's kernel and appends a small, locally built CPIO archive to the original initrd in RAM. The ISO and the USB drive's filesystem contents stay unchanged. The [setup script](initrd/setup.sh) locates the partition by PARTUUID and marks it read-only. Do not reconnect it, remount it writable or change its contents during the session. Avoid attaching cloned drives with identical partition UUIDs.

With ext4 and an available driver the script can mount the filesystem and attach the ISO to a read-only loop device. The tested NixOS initrd lacks that driver, so all extended live boots above used Device Mapper. The direct mount path has not been validated on another NixOS image.

The [ext4](initrd/ext4.c) and [exFAT](initrd/exfat.c) helpers read filesystem metadata in userspace and emit `dm-linear` ranges relative to the partition, in 512-byte sectors. The ext4 helper maps holes to a sparse read-only loop device. The initrd needs `dmsetup` and kernel Device Mapper support. No third-party kernel modules are injected. Only use trusted, cleanly unmounted media. The Debian images emitted a missing GRUB font warning but reached the live shell. Neither the boot profiles nor the mapping helpers are a security boundary.

Synthetic tests check native and assisted selection, Esc back to the original configuration, addition, replacement, removal, unsupported images, and byte-for-byte reconstruction of fragmented exFAT and sparse ext4 files. Live boots are checked separately.
