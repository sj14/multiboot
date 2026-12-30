# Compatibility

Tests use QEMU x86-64, a single emulated USB drive, no network and no internal disk. A successful test means the live environment or installer started. It does not cover installation to disk, persistence, real hardware or other versions.

## UEFI (OVMF)

The table records UEFI tests. Debian Live was retested on exFAT with the three-partition drive.

| Image | exFAT | Boot method |
| --- | --- | --- |
| Ubuntu 26.04.1 LTS Live Server amd64 | Installer language selection | Assisted, `/boot/grub/grub.cfg` |
| Ubuntu 24.04.5 LTS Live Server amd64 | Installer language selection | Assisted, `/boot/grub/grub.cfg` |
| Debian Live 13.8.0 Standard amd64 | Live shell | Assisted, `/boot/grub/grub.cfg` |
| Debian 13.8.0 Netinst amd64 | Network hardware detection | Assisted, graphical installer |
| Arch Linux 2026.12.01 x86_64 | Live root shell | Native, `/boot/grub/loopback.cfg` |
| NixOS Minimal 27.05pre1153835.c4761e97a7a1 | Live shell | Assisted, `/EFI/BOOT/grub.cfg` |

## Legacy BIOS (SeaBIOS)

Debian Live 13.8.0 Standard amd64 reached the live shell on exFAT with the same assisted boot method as UEFI. Debian's GRUB configuration requests the EFI-only `efi_gop` and `efi_uga` modules even in BIOS mode. Their missing-module messages did not prevent booting.

Arch Linux 2026.12.01 x86_64 reached its live root shell on exFAT using native loopback boot.

Ubuntu Server and NixOS have not been verified under BIOS. The BIOS path requires a PC capable of booting GPT USB media and an x86-64 CPU for the supplied initramfs. Windows Setup is available only through UEFI.

## Checksums (SHA-256)

```text
cc8a95cde20f6ced61a322420de00f10cc3c90ced545daa46cb9c1a117f1d927  ubuntu-26.04.1-live-server-amd64.iso
f8afaefe7db7f33017f6b510526f565867b4482977c68e8b2d3b6471f274f468  archlinux-2026.12.01-x86_64.iso
becf3421eb08a4f1aa53787cb0a300534796947922a1cb088772341119e6b293  nixos-minimal-27.05pre1153835.c4761e97a7a1-x86_64-linux.iso
fc9822eea307a45ad3ff0ab4649c977658710c681cadbf2ae5efef4347c67394  debian-live-13.8.0-amd64-standard.iso
3770c7a54890f7574a68a8b402e553806a81d6bccfb379554caad3a9a857931e  debian-13.8.0-amd64-netinst.iso
97f3d7ffb032c3eb3b23d2c8be9cc76e60c2c1f2c0146ba5ba9fe01cafae0fd8  ubuntu-24.04.5-live-server-amd64.iso
```

## Windows Setup

Tested `Windows11_Client_x64_de-de_26300_9457.iso` on exFAT with 6 GiB of guest RAM. The local SHA-256 was `193bbde65ec84e298a1c798959489c8375ed501cf973c6d37fa52bb22ee8d43b`. This identifies the test input; it does not authenticate its publisher.

- QEMU reached the German Windows 11 language selection. In WinPE, `dism /english /get-wiminfo /wimfile:D:\sources\install.wim` listed the images through index 10 and completed successfully. Drive letters vary. No target disk was attached and no installation was performed.
- GRUB reads the ISO's UDF filesystem and detects `sources/boot.wim` and `efi/microsoft/boot/bcd`. It requires an x64 EFI loader, `boot/boot.sdi`, `setup.exe` and either `sources/install.wim` or `sources/install.esd`. ESD and other Windows versions remain untested. Split WIMs and standalone PE images are unsupported.
- The [GRUB module](grub/mbwindows.c) stages the EFI boot files and `boot.wim` in memory. It exposes a flat, read-only view implementing the file operations used by [wimboot](https://ipxe.org/wimboot) 2.9.0. Recheck this interface when upgrading wimboot. No `install.wim` copy is needed in RAM.
- wimboot adds the launch configuration, source PARTUUID and ISO path, and [helper](windows/setup.c) to the in-memory WinPE environment. After `wpeinit`, the helper locates the selected GPT partition, mounts the ISO read-only with Windows Virtual Disk APIs, matches the resulting CD device to its drive letter, checks for installation media and launches Setup. The original ISO is unchanged. The USB data partition itself can still be writable in Windows.

## How the Linux boot method is selected

[GRUB](grub.cfg) checks for menu files inside the selected ISO. The checksums above identify the test inputs. Neither checksums nor release identifiers participate in boot selection.

1. If `/boot/grub/grub.cfg` or `/EFI/BOOT/grub.cfg` exists, use the first one found for assisted boot. This requires a GPT partition UUID and a simple filename as described in the [README](README.md).
2. Press Esc during the three-second prompt to skip the extension. Native mode exports `iso_path` and loads `/boot/grub/loopback.cfg` if present, otherwise the standard menu. Images with only a loopback menu always use native mode.
3. If none of these files exists, the image is reported as unsupported. After Linux takes over, changing boot methods requires a reboot.

## Assisted boot

The ISO's menu chooses the kernel, initrd files and boot parameters. GRUB resolves built-in commands before script functions, so the [mbconfig module](grub/mbconfig.c) temporarily registers higher-priority `linux` and `initrd` commands while the menu runs. It delegates to the original commands, adding `rdinit=/multiboot/init`, the data partition UUID, the ISO path, `live-media=/dev/mapper/multiboot` and one CPIO archive after the original initrds. It removes the temporary commands on return.

The [bootstrap process](initrd/init.c) starts a worker and immediately executes the original `/init` as PID 1. This lets the distribution load its own drivers and start device discovery. The [worker](initrd/setup.sh) waits for the selected partition by PARTUUID, makes it read-only and exposes the ISO as a block device. The [exFAT helper](initrd/exfat.c) translates file extents into read-only Device Mapper ranges. If Device Mapper is unavailable, the worker can try mounting the data filesystem and creating a loop device; this fallback has not been validated in a live boot.

Debian Netinst needs access to `/cdrom` before it can load more installer components. GRUB adds the ISO's own `md-modules`, `dmsetup` and `libdevmapper` installer packages to the initramfs. The worker loads the Device Mapper module for the running kernel and mounts the mapped ISO read-only at `/cdrom`. This depends on the Debian amd64 package paths and XZ compression used by the tested image.

## Diagnosing assisted boot

The worker prints progress and the failed step to the console. In an early shell, run `cat /run/multiboot.log` to see the commands' error messages. The log lives in RAM and may disappear when the installer switches roots. For a shell trace, edit the ISO's GRUB entry with **e**, add `mb.debug` to the `linux` line before `---`, and boot with **Ctrl+X**. Native boot skips the worker.

## Limits

- Assisted mode targets GRUB menus using `linux` and `initrd`. Other loaders, an existing `rdinit=`, unusual paths or missing initrd tools can prevent a boot. Native mode depends on the ISO's own support.
- The worker needs `/bin/sh`, device discovery via `/dev/disk/by-partuuid`, early userspace tools including `blkid` and `blockdev`, and usually `dmsetup` with kernel Device Mapper support. The ISO must keep searching for its live media long enough for the mapping to appear.
- Verify the ISO before copying. Use cleanly unmounted media, avoid duplicate partition UUIDs and keep the drive connected and read-only during assisted boot.
- Both tested Ubuntu Server menus emit a `grub_platform` command error from the ISO's own configuration. Both reached the installer language selection on exFAT.

Synthetic tests check menu selection, Esc, addition, replacement, removal, unsupported images, and byte-for-byte reconstruction of fragmented exFAT files. Live boots are checked separately.
