# Multiboot

Boot Linux ISO files from a USB drive on x86-64 UEFI computers. Once the drive is prepared, use any file manager to add or remove images. The target needs no installed OS. This is an experimental project; see [test results](COMPATIBILITY.md) before relying on it.

## Prepare a drive

Use an x86-64 Linux host with Nix flakes, udev and kernel support for the chosen filesystem. Build as an ordinary user from this checkout. The installer targets removable USB disks named `/dev/sdX`. It does not support fixed disks, Secure Boot, legacy BIOS or Windows installers.

**Installation destroys all partitions on the selected disk.** Back it up first. Disconnect unrelated removable disks, disable automount and unmount all partitions on the target. Use a normal host session, not a container or private mount namespace. Inspect the disk model, serial, size and mount points before proceeding.

```sh
nix build
lsblk -o NAME,MODEL,SERIAL,SIZE,TRAN,RM,MOUNTPOINTS
```

The default data filesystem is ext4. Use Linux to copy images; Windows and macOS lack native ext4 write support. For cross-platform copying, append `exfat` to the install command. The tested Ubuntu Server images use an additional initramfs on exFAT. Changing filesystems later requires backing up and reinstalling.

Replace `/dev/sdX` with the whole USB disk. Check the displayed identity again before typing the requested confirmation. Keep the drive connected until the command finishes.

```sh
sudo ./result/bin/multiboot install /dev/sdX
```

This creates a 256 MiB FAT32 EFI partition and a data partition named `MBDATA`. No firmware variables are changed. `nix run . --` also exposes the installer when already running as root.

## Boot an ISO

1. Verify the ISO against its publisher's checksums or signatures. Selecting an image runs code from it with full access to the machine.
2. Copy the file to `MBDATA/isos/` directly. Use a simple name such as `ubuntu.iso` with a lowercase extension and no spaces. Use only ASCII letters, digits, dots, underscores, `+` and `-`. Eject safely.
3. On a machine with Secure Boot disabled, select the USB drive in the firmware boot menu. Choose the ISO. When an extension is selected, wait three seconds for automatic boot or press Esc for the original menu. Otherwise choose an entry in the ISO menu.

GRUB scans the directory each time. It prefers native loopback boot. [Tested exceptions](COMPATIBILITY.md) for Ubuntu Server and NixOS use a supplemental initramfs. This temporarily makes the USB data partition read-only. Keep it connected throughout the session. A menu entry alone does not establish compatibility.

## Update

Back up the drive and unmount both partitions. Rebuild from the desired checkout, verify the device as above and run:

```sh
nix build
sudo ./result/bin/multiboot update /dev/sdX
```

The updater checks the partition layout and filesystem labels, stages and verifies the new EFI executable, then replaces the old one. Keep power connected. An interrupted update can leave the drive unbootable.

## Build and test

`flake.lock` pins nixpkgs. GRUB's `grub-mkstandalone` embeds [grub.cfg](grub.cfg) in the removable boot file. No local GRUB installation is needed. The EFI file embeds two supplemental CPIO archives built from [initrd](initrd) with musl, libexfat and libext2fs from the pinned nixpkgs sources. Inspect them with `nix build .#initrds` and `cpio -it < result/nixos.cpio`. The installer uses util-linux, systemd's udev tools, dosfstools, e2fsprogs, exfatprogs and mtools. QEMU, OVMF, xorriso and the checksum-pinned Python FATtools wheel are for tests only.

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

See [PLAN.md](PLAN.md) for milestones. Licensed under [GPL-3.0-or-later](LICENSE). No code was copied from other multiboot projects.
