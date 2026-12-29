# Multiboot

Boot Linux ISO files and experimental Windows 11 installation media from a USB drive on x86-64 UEFI computers. Once the drive is prepared, use any file manager to add or remove images. The target needs no installed OS. This is an experimental project; see [test results](COMPATIBILITY.md) before relying on it.

## Prepare a drive

Use an x86-64 Linux host with Nix flakes, udev and kernel support for the chosen filesystem. Build as an ordinary user from this checkout. The installer targets removable USB disks named `/dev/sdX`. It does not support fixed disks, Secure Boot or legacy BIOS.

**Installation destroys all partitions on the selected disk.** Back it up first. Disconnect unrelated removable disks, disable automount and unmount all partitions on the target. Use a normal host session, not a container or private mount namespace. Inspect the disk model, serial, size and mount points before proceeding.

```sh
nix build
lsblk -o NAME,MODEL,SERIAL,SIZE,TRAN,RM,MOUNTPOINTS
```

New drives use exFAT by default so files can be copied from Linux, Windows and macOS. For ext4, append `ext4` to the install command. Updates preserve the existing filesystem. Changing filesystems later requires backing up and reinstalling.

Replace `/dev/sdX` with the whole USB disk. Check the displayed identity again before typing the requested confirmation. Keep the drive connected until the command finishes.

```sh
sudo ./result/bin/multiboot install /dev/sdX
```

This creates a 256 MiB FAT32 EFI partition and a data partition named `MBDATA`. No firmware variables are changed. `nix run . --` also exposes the installer when already running as root.

## Boot an ISO

1. Verify the ISO against its publisher's checksums or signatures. Selecting an image runs code from it with full access to the machine.
2. Copy the file to `MBDATA/isos/` directly. Use a simple name such as `ubuntu.iso` with a lowercase extension and no spaces. Use only ASCII letters, digits, dots, underscores, `+` and `-`. Eject safely.
3. On a machine with Secure Boot disabled, select the USB drive in the firmware boot menu. Choose the ISO. If prompted, wait three seconds for assisted boot or press Esc for native boot. Choose an entry in the ISO menu.

GRUB scans the directory on each boot. Linux images with a standard GRUB menu use a common supplemental initramfs. Images with only `loopback.cfg` use their own loopback support. Assisted boot makes the USB data partition read-only for the session. Keep the drive connected. See [boot methods and limitations](COMPATIBILITY.md) if an image fails to start.

## Windows 11 Setup (experimental)

Use the default **exFAT** layout. Windows PE cannot read the ext4 layout. Copy a trusted Windows x64 installation ISO into `/isos/` just like a Linux ISO. Select it from the menu and keep the drive connected. No separate extraction step or Microsoft files in this repository are required. If the stick already runs an earlier release on exFAT, update its EFI file as described below.

The tested German Windows 11 image reached Setup, and DISM read the edition list from the mounted ISO. A complete installation, Secure Boot and physical hardware have not been tested. See [Windows boot details](COMPATIBILITY.md#windows-setup).

## Update

Back up the drive and unmount both partitions. Rebuild from the desired checkout, verify the device as above and run:

```sh
nix build
sudo ./result/bin/multiboot update /dev/sdX
```

The updater checks the partition layout and filesystem labels, stages and verifies the new EFI executable, then replaces the old one. Keep power connected. An interrupted update can leave the drive unbootable.

## Build and test

`flake.lock` pins nixpkgs. GRUB's `grub-mkstandalone` embeds [grub.cfg](grub.cfg) in the removable boot file. No local GRUB installation is needed. Nix builds GRUB from source with the [Linux](grub/mbconfig.c) and [Windows](grub/mbwindows.c) modules. It embeds the pinned nixpkgs build of iPXE wimboot and a [WinPE launcher](windows/setup.c) cross-compiled with MinGW-w64. The EFI file embeds one supplemental CPIO archive built from [initrd](initrd) with musl, libexfat and libext2fs. Inspect it with `nix build .#initrds` and `cpio -it < result/multiboot.cpio`. The installer uses util-linux, systemd's udev tools, dosfstools, e2fsprogs, exfatprogs and mtools. QEMU, OVMF, xorriso and the checksum-pinned Python FATtools wheel are for tests only.

```sh
nix build .#efi
(cd result && sha256sum -c SHA256SUMS)
nix build .#efi --rebuild
nix develop -c python3 -Wignore::SyntaxWarning tests/extents.py
nix develop -c python3 tests/check.py
nix flake check -L
```

The rebuild asks Nix to compare outputs on this machine. Independent cross-host reproducibility remains to be verified. The menu test creates synthetic ISOs, executes their GRUB configurations and checks removal. The installer test requires KVM and runs inside a disposable NixOS VM.

For a live test, supply a verified ISO and allow space for three copies plus overhead. `nix develop -c tests/live.sh /absolute/path/image.iso` runs two fresh VMs in sequence, first ext4 and then exFAT, without internal disks or networking. To select a single layout set `DATA_FS=ext4` or `DATA_FS=exfat` before the command. Inspect `screen.ppm` and `guest.log` in the printed directory; timed key presses may need adjustment. Remove the scratch directory after review.

To test a local Windows image, run `nix develop -c tests/live.sh --windows /absolute/path/windows.iso`. This uses a temporary exFAT image, 6 GiB guest RAM, no target disk and one Enter key press. Set `BOOT_SECONDS=180` before the command on slow hosts. Inspect `screen.ppm` for the setup screen; a successful QEMU exit alone does not establish a successful boot.

See [PLAN.md](PLAN.md) for milestones. Licensed under [GPL-3.0-or-later](LICENSE). No code was copied from other multiboot projects.
