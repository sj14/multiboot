# Multiboot project plan

An independent open-source project for booting multiple Linux ISOs from one USB drive. Friends should be able to use a prepared drive without Linux or Nix.

## Usage

1. Back up the drive. Initial installation repartitions it.
2. Prepare the drive once under Linux.
3. Copy unmodified ISO files into `/isos/` and eject the drive.
4. Select the USB drive in the target machine's UEFI menu and choose an ISO in GRUB.

Use a file manager to add, replace or remove images. GRUB rebuilds the menu on every boot. Everything works offline.

## Where does GRUB come from?

[isoboot](https://github.com/nitingupta910/isoboot) uses the setup machine's `grub-install` to install GRUB on the USB drive. It too can boot a computer with no OS installed.

Multiboot will build GRUB and its modules from the nixpkgs revision pinned in `flake.lock`. This lets us test and distribute the same boot files independently of the local GRUB installation. The target needs no GRUB installation, Nix or internal drive.

## First release (v0.1.0)

Target: x86_64 UEFI with Secure Boot disabled.

| GPT partition | Filesystem | Contents |
| --- | --- | --- |
| EFI, 256 MiB | FAT32 | `/EFI/BOOT/BOOTX64.EFI`, GRUB configuration |
| Data, remaining space | exFAT (default) or ext4 | `/isos/` and personal files |

Decision: use exFAT by default for new drives. Ubuntu Server boots natively on ext4 and with an additional initramfs on exFAT. See [test results](COMPATIBILITY.md).

### 1. Verify bootability first

- Build a test image with a Nix flake and standard GRUB. Use the removable media path without changing firmware entries.
- Boot QEMU with OVMF, fresh UEFI variables and only the USB drive.
- Test Ubuntu Live and NixOS first. Verify that each finds its ISO on exFAT and reaches the live system. Seeing GRUB alone is insufficient.
- Document missing early exFAT support and evaluate alternatives before settling on a filesystem.

### 2. ISO detection and compatibility

- Scan `/isos/*.iso` at boot and prefer each image's `boot/grub/loopback.cfg` where possible.
- Keep custom parameters in separate distribution configurations. Flag unknown images as unsupported.
- Additional candidates: Arch Linux, Debian Live, Fedora, Linux Mint, SystemRescue, GParted Live and Clonezilla.
- Publish version, checksum, boot method and result per ISO. Claim support only for tested variants that passed.

### 3. Installation and updates

- Provide Linux `install` and `update` commands via `nix run`.
- Display model, size and path, reject system drives and require explicit confirmation before wiping.
- Validate the layout before updating only EFI boot files. Compare data checksums before and after updates.
- Add, replace and remove an ISO. Verify the menu reflects each change after reboot.

### 4. Release

- Choose a project license. Review licenses before reusing code from isoboot, [GLIM](https://github.com/thias/glim) or [MultiOS-USB](https://github.com/Mexit/MultiOS-USB).
- Document dependencies and build steps. Avoid undocumented binaries, custom kernel modules and ISO modifications.
- Run QEMU tests in public CI. Build EFI files twice independently and compare byte for byte before claiming reproducibility.
- Publish boot files with checksums, setup instructions and known limitations.

## Future options

- Standalone Linux installer without Nix.
- Ready-made image for graphical writers once partition and filesystem expansion to full drive capacity is solved.
- Evaluate Secure Boot, legacy BIOS and Windows installation media separately for effort and maintainability.

## Next steps after the Linux prototype

- Validate more NixOS releases and the direct loop mount path. Keep unknown builds on their own boot configuration until tested.
- Verify the default exFAT layout on physical hardware. Keep the existing layout on update.
- Investigate Windows separately: build iPXE wimboot from pinned source, boot WinPE from an unmodified user-provided ISO and verify access to `sources/install.wim` or `install.esd` after firmware handoff. The Linux initramfs cannot provide that access to Windows.
