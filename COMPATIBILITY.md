# Compatibility

## Standalone EFI applications and UKIs

QEMU booted the Talos v1.15.0 `metal-amd64-uki.efi` to the maintenance dashboard with `-cpu max`. The ARM64 `metal-arm64-uki.efi` reached `/sbin/init` and detected the USB disk. Both ran from `/efi/Talos/` on exFAT with networking disabled. Physical hardware and installation remain unverified.

Automated tests launch a standalone GRUB EFI application from a nested directory on emulated USB storage under x86-64 OVMF and ARM64 AAVMF.

## IA32 UEFI (experimental)

QEMU booted a synthetic amd64 Linux ISO from emulated USB storage through `BOOTIA32.EFI` on a 64-bit x86 CPU. Native boot reached BusyBox. Assisted boot confirmed 32-bit EFI firmware in Linux and verified the SHA-256 digest of the read-only ISO mapping. Distribution ISOs, physical devices and a complete installation remain unverified on IA32 UEFI.

## ARM64 UEFI (AAVMF, experimental)

QEMU `virt` booted the following images from an emulated USB drive through `BOOTAA64.EFI`. Physical ARM64 machines and a complete ARM64 installation remain unverified.

| Image | exFAT | Boot method |
| --- | --- | --- |
| Debian 13.8.0 Netinst arm64 | Detected installation media and started loading components | Assisted, text installer |
| Synthetic ARM64 Linux ISO | BusyBox userspace; read-only mapping matched the original ISO byte for byte | Assisted, `/boot/grub/grub.cfg` |
| Synthetic ARM64 Linux ISO | BusyBox userspace | Native, `/boot/grub/loopback.cfg` |

## x86-64

The following boot tests use QEMU x86-64, a single emulated USB drive, no network and no internal disk. A successful boot means the live environment or installer started. Real hardware and other versions need separate testing.

## UEFI (OVMF)

The table records UEFI tests. With the method menu, selecting **Assisted** on Debian Live and **Native** on Arch Linux reached their respective live shells.

| Image | exFAT | Boot method |
| --- | --- | --- |
| Ubuntu 26.04.1 LTS Live Server amd64 | Installer language selection | Assisted, `/boot/grub/grub.cfg` |
| Ubuntu 24.04.5 LTS Live Server amd64 | Installer language selection | Assisted, `/boot/grub/grub.cfg` |
| Debian Live 13.8.0 Standard amd64 | Live shell | Assisted, `/boot/grub/grub.cfg` |
| Debian 13.8.0 Netinst amd64 | Network hardware detection | Assisted, graphical installer |
| Alpine Standard 3.25.1 x86_64 | Login | Assisted, Device Mapper from modloop |
| FreeBSD 15.2 RELEASE amd64 bootonly | Installer welcome screen with contiguous and fragmented (two extents) ISO | Main menu, automatic EFI DVD and GEOM adapter |
| Arch Linux 2026.12.01 x86_64 | Live root shell | Native, `/boot/grub/loopback.cfg` |
| LiberNT clang amd64 release 840e8cd5638 | Desktop with contiguous and fragmented (six extents) ISO | Virtual EFI DVD, x86-64 |
| NixOS Minimal 27.05pre1153835.c4761e97a7a1 | Live shell | Assisted, `/EFI/BOOT/grub.cfg` |

The separate [offline installation test](tests/debian.py) installed Debian 13.8.0 Netinst amd64 onto a blank virtual disk under UEFI and reached the installed system's login prompt with the USB drive removed. It uses a temporary copy with a serial text installer menu and automated answers. The graphical boot test uses the original ISO.

## Haiku (x86-64 OVMF)

Haiku R1/beta6 Anyboot reaches the welcome screen as a QEMU CD-ROM. With the ISO stored on exFAT, both **Native EFI** and **EFI DVD** load the kernel, which then reports `PANIC: did not find any boot partitions!`. The virtual EFI DVD is unavailable after the kernel takes over.

In a test USB image, **Native EFI** reached the welcome screen after copying the ISO's BFS partition (1,400 MiB starting at byte offset 6 MiB) into a separate Haiku BFS GPT partition on the same drive. These offsets are specific to the tested image. The installer does not create this partition.

## Linux via EFI DVD (x86-64 OVMF)

Select the ISO, then **EFI DVD** (**d**). The combined method uses both virtual initramfs files and the EFI `LoadFile2` protocol. It maps the original ISO read-only before restoring the distribution’s `/init`. The results below include QEMU/KVM tests of the combined prototype with original menus. Alpine and Debian Live also reached login and the live shell respectively using the three-second default in the regular build. Physical firmware and installation to disk remain unverified for this method.

| ISO | Result |
| --- | --- |
| Ubuntu Server 24.04.5 and 26.04.1 LTS amd64 | Installer language selection |
| Ubuntu Mini ISO 26.04 amd64 | ISO mapped; waited for networking |
| Debian Live 13.8.0 Standard amd64 | Live user shell |
| Debian 13.8.0 Netinst amd64 | Graphical installer passed media detection and reached network hardware detection |
| Arch Linux 2026.12.01 x86_64 | Live root shell |
| NixOS Minimal 27.05pre1153835.c4761e97a7a1 | Live user shell |
| Fedora Server 45-1.4 Netinst x86_64 | Graphical installer language selection (virtual initrd replacement) |
| Alpine Standard 3.25.1 x86_64 | Login with Device Mapper from modloop |

## Legacy BIOS (SeaBIOS)

Debian Live 13.8.0 Standard amd64 reached the live shell and Debian 13.8.0 Netinst amd64 reached network hardware detection in the graphical installer. Both used assisted boot on exFAT. Debian's GRUB configuration requests the EFI-only `efi_gop` and `efi_uga` modules even in BIOS mode. Their missing-module messages did not prevent booting.

Arch Linux 2026.12.01 x86_64 reached its live root shell on exFAT using native loopback boot.

NixOS Minimal 27.05pre1153835.c4761e97a7a1 reached its live shell on exFAT using assisted boot with `/EFI/BOOT/grub.cfg`. Both Arch and NixOS were retested under SeaBIOS and OVMF after moving ISO sector mapping to GRUB.

Ubuntu Server has not been verified under BIOS. The BIOS path requires a PC capable of booting GPT USB media and an x86-64 CPU for the supplied initramfs. Windows Setup is available only through UEFI.

## Checksums (SHA-256)

```text
2e7f55cb194892d3b5d0fb186bef78fd44cb8cde1da58a3e0df4aea9fb3ad95e  LiberNT-clang-amd64-release-840e8cd5638.iso
13057c3b790989a1a37a7543818545152a78d6eb7e90c8cbe7b48e98fc19fbc9  alpine-standard-3.25.1-x86_64.iso
a1e916f139a05955b943cf183b020780cca9c399b02b8f5ec4354c9e5c1dff1a  Fedora-Server-netinst-x86_64-45-1.4.iso
f600837892e4379461bf73e6c01d15bf36902898b42541e7c0d22a296906c83e  ubuntu-mini-iso-26.04-mini-iso-amd64.iso
cc8a95cde20f6ced61a322420de00f10cc3c90ced545daa46cb9c1a117f1d927  ubuntu-26.04.1-live-server-amd64.iso
f8afaefe7db7f33017f6b510526f565867b4482977c68e8b2d3b6471f274f468  archlinux-2026.12.01-x86_64.iso
becf3421eb08a4f1aa53787cb0a300534796947922a1cb088772341119e6b293  nixos-minimal-27.05pre1153835.c4761e97a7a1-x86_64-linux.iso
fc9822eea307a45ad3ff0ab4649c977658710c681cadbf2ae5efef4347c67394  debian-live-13.8.0-amd64-standard.iso
3770c7a54890f7574a68a8b402e553806a81d6bccfb379554caad3a9a857931e  debian-13.8.0-amd64-netinst.iso
f4e05f67b5c74e3ff7b24c2a8f889960f9eb31fe0c1ac8513d27d5656958b6b3  debian-13.8.0-arm64-netinst.iso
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

After ISO selection, GRUB marks the first available method as **(recommended)** and waits for input. Press Enter to accept it, or use the arrow keys and Enter or a shortcut to choose another method. Once Linux takes over, reboot to change methods.

1. **EFI DVD (d)** requires x86-64 UEFI and an EFI loader or El Torito boot record. A boot record alone does not guarantee a compatible EFI loader. The initramfs needs storage and ISO 9660 support. A loader that transforms or combines archives can prevent `/init` recovery.
2. **Assisted (a)** uses `/boot/grub/grub.cfg` or `/EFI/BOOT/grub.cfg`. Both mapped methods require exFAT, a GPT partition UUID and a simple filename as described in the [README](README.md).
3. **Native (n)** exports `iso_path` and loads `/boot/grub/loopback.cfg` if present, otherwise the standard menu. Without a GRUB menu, Native EFI can start a detected DVD without the Linux supplement.

## Assisted boot

The ISO's menu chooses the kernel, initrd files and boot parameters. GRUB resolves built-in commands before script functions, so the [mbconfig module](grub/mbconfig.c) temporarily registers higher-priority `linux` and `initrd` commands while the menu runs. It delegates to the original commands, adding `rdinit=/multiboot/init`, the data partition UUID, the ISO path and one CPIO archive after the original initrds. It removes the temporary commands on return.

Assisted and EFI DVD use the same [early init](initrd/early-init). It loads storage drivers, probes partitions by GPT UUID and maps the ISO before the distribution starts device discovery. Assisted leaves the original `/init` intact and executes it directly. Only DVD needs to recover `/init` from the ISO. Both pass `LIVE_MEDIA=/dev/mapper/multiboot` to live-boot and install a udev rule for the already active mapping.

When the ISO loads its initrd, [GRUB](grub/mbmap.c) walks the exFAT allocation metadata and combines adjacent runs. It adds the resulting sector map as `/multiboot/map` in the initramfs. An exFAT volume marked dirty, a file with uninitialized data, or a map exceeding the 4 MiB buffer prevents assisted boot. The map is valid only while the file stays in place. Eject the drive cleanly after copying and leave it connected throughout boot.

Setup waits up to 30 seconds for the selected partition by PARTUUID. The [mapping script](initrd/mapper.sh) checks sector ranges against the partition size, makes the partition read-only with `blockdev` and activates a read-only linear mapping with `dmsetup`. It verifies device identity, size and read-only state at `/dev/mapper/multiboot`. If verification fails it requests removal of the new mapping.

For Debian Netinst, GRUB adds the ISO's own `md-modules` installer package to the initramfs. The [Debian script](initrd/debian.sh) loads the matching `dm-mod` module and registers a temporary udev rule identifying the mapping as optical media. Debian's `cdrom-detect` then mounts the ISO at `/cdrom` and configures the offline package source. This requires a unique matching package under `/pool/main/l/linux*`, XZ compression and udev support.

## Diagnosing assisted boot

The early init prints progress to the console. If mapping fails, reboot and try Native. For a shell trace, edit the ISO's GRUB entry with **e**, add `mb.debug` to the `linux` line before `---`, and boot with **Ctrl+X**. Assisted writes diagnostics to `/run/multiboot.log` in the initramfs. The distribution may replace `/run` during startup.

## Limits

- Assisted mode targets GRUB menus using `linux` and `initrd`. Other loaders, an existing `rdinit=`, unusual paths or missing initrd tools can prevent a boot. Native mode depends on the ISO's own support.
- Both mapped methods require early access to storage drivers and kernel Device Mapper support. Multiboot supplies its own shell, `blkid`, `blockdev` and `dmsetup`. The ISO still provides `modprobe` when needed, and Debian Netinst provides `ar`. If Device Mapper is unavailable, try Native with **n**.
- Verify the ISO before copying. Use cleanly unmounted media, avoid duplicate partition UUIDs and keep the drive connected and read-only during assisted boot.
- Both tested Ubuntu Server menus emit a `grub_platform` command error from the ISO's own configuration. Both reached the installer language selection on exFAT.

Synthetic tests check menu selection, Native override, addition, replacement, removal, unsupported images, and byte-for-byte reconstruction of contiguous and fragmented exFAT files. They also check rejection of dirty volumes and incomplete files. Live boots are checked separately.
