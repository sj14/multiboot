# Multiboot

Boot Linux ISOs on x86-64 computers with UEFI or legacy BIOS using the same USB drive. Experimental Windows 11 Setup requires UEFI and exFAT. Once the drive is prepared, use any file manager to add or remove images. The target needs no installed OS. See [test results](COMPATIBILITY.md) before relying on it.

Both installers require a removable USB disk with 512-byte logical sectors. They create three GPT partitions: a 2 MiB BIOS boot area, a 256 MiB FAT32 EFI partition and the remaining space for `MBDATA`. Older two-partition prototypes require a backup and a fresh installation. Secure Boot and 32-bit-only CPUs are unsupported. Some older BIOS implementations cannot boot GPT USB drives.

## Prepare a drive without Nix

Use an x86-64 Linux host with `/bin/sh`, running udev and kernel support for exFAT or ext4. The archive includes Bash, the disk utilities, their libraries and both boot loaders. No package installation or network connection is needed after downloading.

Download `multiboot-linux-x86_64.tar.gz` and `SHA256SUMS` from the same trusted [GitHub release](https://github.com/sj14/multiboot/releases). Use an empty, private directory on a filesystem that supports symlinks and execution. Avoid `:` and `;` in the path. Keep the extracted directory together and protected from other users: you will run its contents as root. Verify that the archive reports `OK` before extracting it. Checksums detect corruption; trust in the release depends on GitHub and the publisher.

```sh
sha256sum --check --ignore-missing SHA256SUMS
```

```sh
tar -xzf multiboot-linux-x86_64.tar.gz
cd multiboot-linux-x86_64
```

For a previously prepared drive, skip to **Update**.

**Initial installation erases the entire selected disk.** Back it up, disconnect unrelated removable drives, disable automount and unmount all partitions on the target. Use a normal host session. Only removable USB disks named `/dev/sdX` are supported. Check the model, serial, size and mount points:

```sh
./bin/lsblk -o NAME,MODEL,SERIAL,SIZE,TRAN,RM,MOUNTPOINTS
```

Replace `/dev/sdX` with the whole USB disk. Append `ext4` for a Linux-only drive. Verify the displayed identity before confirming. Keep the drive connected until the command finishes.

```sh
sudo ./multiboot install /dev/sdX
```

Continue with **Boot an ISO**.

## Prepare a drive with Nix

Use an x86-64 Linux host with Nix flakes, udev and kernel support for the chosen filesystem. Build as an ordinary user from this checkout. The installer targets removable USB disks named `/dev/sdX`.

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

No firmware variables are changed. `nix run . --` also exposes the installer when already running as root.

## Boot an ISO

1. Verify the ISO against its publisher's checksums or signatures. Selecting an image runs code from it with full access to the machine.
2. Copy the file to `MBDATA/isos/` directly. Use a simple name such as `ubuntu.iso` with a lowercase extension and no spaces. Use only ASCII letters, digits, dots, underscores, `+` and `-`. Eject safely.
3. On a machine with Secure Boot disabled, select the USB drive in the firmware boot menu. Choose the ISO. If prompted, wait three seconds for assisted boot or press Esc for native boot. Choose an entry in the ISO menu.

GRUB scans the directory on each boot. Linux images with a standard GRUB menu use a common supplemental initramfs. Images with only `loopback.cfg` use their own loopback support. Assisted boot makes the USB data partition read-only for the session. Keep the drive connected. See [boot methods and limitations](COMPATIBILITY.md) if an image fails to start.

## Windows 11 Setup (experimental)

Use the default **exFAT** layout and choose the **UEFI** entry for the USB drive in the firmware boot menu. Windows PE cannot read the ext4 layout. Copy a trusted Windows x64 installation ISO into `/isos/` just like a Linux ISO. Select it from the menu and keep the drive connected. No separate extraction step or Microsoft files in this repository are required.

The tested German Windows 11 image reached Setup, and DISM read the edition list from the mounted ISO. A complete installation, Secure Boot and physical hardware have not been tested. See [Windows boot details](COMPATIBILITY.md#windows-setup).

## Update

Back up the drive, disable automount and unmount all partitions. Verify the device as above. From the newly verified and extracted release directory run:

```sh
sudo ./multiboot update /dev/sdX
```

Or, from the desired Nix checkout:

```sh
nix build
sudo ./result/bin/multiboot update /dev/sdX
```

The updater checks the partition layout and filesystem labels, replaces the EFI executable and `BIOS.TAR`, and rewrites the BIOS core and first 440 bytes of the MBR. Keep power connected. An interrupted update can leave the drive unbootable.

## Build and test

`nix build .#bios` builds GRUB for `i386-pc`. The [embedding script](grub/embed.py) sets the boot sector and contiguous core block list for the BIOS partition at LBA 2048. The core opens `BIOS.TAR` on the EFI partition for modules, the shared GRUB menu and the supplemental initramfs. The Windows module is EFI-only. The menu tests boot each image with SeaBIOS and OVMF. For a BIOS live test, prefix the Linux live test command below with `FIRMWARE=bios`.

`flake.lock` pins nixpkgs. GRUB's `grub-mkstandalone` embeds [grub.cfg](grub.cfg) in the removable boot file. No local GRUB installation is needed. Nix builds GRUB from source with the [Linux](grub/mbconfig.c) and [Windows](grub/mbwindows.c) modules. It embeds the pinned nixpkgs build of iPXE wimboot and a [WinPE launcher](windows/setup.c) cross-compiled with MinGW-w64. The EFI file embeds one supplemental CPIO archive built from [initrd](initrd) with musl, libexfat and libext2fs. Inspect it with `nix build .#initrds` and `cpio -it < result/multiboot.cpio`. The installer uses util-linux, systemd's udev tools, dosfstools, e2fsprogs, exfatprogs and mtools. QEMU, OVMF, xorriso and the checksum-pinned Python FATtools wheel are for tests only.

```sh
nix build .#efi
(cd result && sha256sum -c SHA256SUMS)
nix build .#efi --rebuild
nix build .#portable -o result-portable
nix develop -c python3 -Wignore::SyntaxWarning tests/extents.py
nix develop -c python3 tests/check.py
nix flake check -L
```

The rebuild asks Nix to compare outputs on this machine. Independent cross-host reproducibility remains to be verified. The menu test creates synthetic ISOs, executes their GRUB configurations and checks removal. Installer tests require KVM. The portable test extracts the archive into a chroot with no Nix store in a disposable VM and exercises both filesystems. The archive's `licenses/` directory contains installer dependency notices; their sources are in `sources/installer/` in `upstream-sources.tar.gz`.

For a live test, supply a verified ISO and allow space for three copies plus overhead. `nix develop -c tests/live.sh /absolute/path/image.iso` runs two fresh VMs in sequence, first ext4 and then exFAT, without internal disks or networking. To select a single layout set `DATA_FS=ext4` or `DATA_FS=exfat` before the command. Inspect `screen.ppm` and `guest.log` in the printed directory; timed key presses may need adjustment. Remove the scratch directory after review.

To test a local Windows image, run `nix develop -c tests/live.sh --windows /absolute/path/windows.iso`. This uses a temporary exFAT image, 6 GiB guest RAM, no target disk and one Enter key press. Set `BOOT_SECONDS=180` before the command on slow hosts. Inspect `screen.ppm` for the setup screen; a successful QEMU exit alone does not establish a successful boot.

## Release process

Before tagging, update the [compatibility results](COMPATIBILITY.md), download instructions and `releases/vX.Y.Z.md`. Check the dependency versions and licenses against `flake.lock`. A pushed `vX.Y.Z` tag runs the normal checks and creates a GitHub release draft using the tested EFI artifact. Verify the downloads as above and review the test results and limitations before publishing manually.

Multiboot is licensed under [GPL-3.0-or-later](LICENSE). The tagged source includes the local GRUB modules, helper programs and build instructions. `nix build .#sources` produces the upstream source archive with original license notices. For v0.1.0 it includes GRUB 2.14 (GPL-3.0-or-later), wimboot 2.9.0 and libexfat 1.4.0 (GPL-2.0-or-later), e2fsprogs 1.47.4 (see its `NOTICE` for component terms) and musl 1.2.6 (MIT; see `COPYRIGHT`). The pinned [nixpkgs tree](https://github.com/NixOS/nixpkgs/tree/a70507a5bf7d2cf17e49402ec3da4471a4d2867d) supplies packaging patches and toolchain definitions.

See [PLAN.md](PLAN.md) for milestones.
