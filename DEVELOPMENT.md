# Multiboot development

## Prepare a drive with Nix

Use an x86-64 Linux host with Nix flakes, udev and kernel support for exFAT. Build as an ordinary user from this checkout. The installer targets removable USB disks named `/dev/sdX`.

**Installation destroys all partitions on the selected disk.** Back it up first. Disconnect unrelated removable disks, disable automount and unmount all partitions on the target. Use a normal host session, not a container or private mount namespace. Inspect the disk model, serial, size and mount points before proceeding.

```sh
nix build
lsblk -o NAME,MODEL,SERIAL,SIZE,TRAN,RM,MOUNTPOINTS
```

New drives use exFAT so files can be copied from Linux, Windows and macOS. Updates require an existing exFAT data partition.

Replace `/dev/sdX` with the whole USB disk. Check the displayed identity again before typing the requested confirmation. Keep the drive connected until the command finishes.

```sh
sudo ./result/bin/multiboot install /dev/sdX
```

No firmware variables are changed. `nix run . --` also exposes the installer when already running as root.

### Go installer

After updating Go dependencies, run `./nix/update-vendor-hash.sh` from the repository root with Go and Nix available. It hashes a fresh vendor directory and updates `vendorHash` in `flake.nix`.

On x86-64 Linux, `nix build .#installer-linux-amd64 -o result-go` builds a single executable for the CLI and GUI. `go-installer` and `installer-gui` are aliases. Start `./result-go/bin/multiboot` without arguments to open the GUI in a desktop session. With neither `WAYLAND_DISPLAY` nor `DISPLAY` set, or when running as root, it prints usage instead. Use `gui`, `--help` or `--version` explicitly to select the interface, show help or print the build revision.

Windows and macOS packages always combine GUI and CLI. On Linux, append `-cli` for a static executable without Shirei. The combined Linux builds use glibc even for CLI commands because Shirei uses purego to load shared libraries. The native x86-64 Nix package uses the Nix dynamic loader. `nix build .#release-installers` produces all seven download archives, including combined Linux executables that use the standard system glibc loaders. `nix build .#portable` produces just the static x86-64 Linux archive.

Cross-compile on x86-64 Linux. The macOS executables are for Apple Silicon and Intel hosts respectively. All installers embed x86 BIOS, x86-64 UEFI, IA32 UEFI and ARM64 UEFI boot files. Copy `result-linux-arm64/bin/multiboot` to a glibc-based ARM64 Linux host. The `installer-linux-arm64-cli` build is static. CI runs both with `--version` under QEMU user emulation.

```sh
nix build .#installer-linux-arm64 -o result-linux-arm64
nix build .#installer-windows-amd64 -o result-windows
nix build .#installer-darwin-arm64 -o result-darwin-arm64
nix build .#installer-darwin-amd64 -o result-darwin-amd64
```

Each output contains `bin/multiboot` (`bin/multiboot.exe` on Windows). Windows builds use the console subsystem so command output can be redirected. A console window may appear when launching the GUI.

Run `./result-go/bin/multiboot list` to inspect devices without root. The same binary accepts the `install` and `update` commands above with the same precautions. The default package includes the GUI. The portable archive ships the static CLI.

The Go binary embeds the BIOS and EFI boot files and a compressed 128 MiB FAT32 template. Nix generates the template with `mkfs.vfat` because the Go FAT32 formatter's fixed 4 KiB clusters would leave fewer than 65,525 clusters at this size. The installer uses `go-filesystems/fat32` to manage boot files and `go-filesystems/exfat` to create `MBDATA` with `/isos` and `/efi`. The Linux CLI needs no external disk utilities or filesystem mounts. From `installer/`, `go build ./cmd/multiboot` builds the CLI and `go build -tags gui ./cmd/multiboot` includes Shirei. These local builds lack boot assets and refuse installation and updates.

The installer writes the three partitions at fixed offsets and checks both GPT copies before updating. Updates require the standard Multiboot layout, the two volume labels and existing boot files. They leave the data partition untouched. Keep the drive connected until the operation finishes.

The Go installer reads Linux sysfs for device identity, USB ancestry, partition layout and sizes. It checks `/proc/self/mountinfo`, `/proc/swaps` and sysfs holders before writing. Run it in the host mount namespace so these checks can see host mounts.

The Linux VM test saves the disk after the Go installer updates it. On a Linux host with KVM, run the following from the repository root to reproduce the installation and boot checks:

```sh
nix build .#checks.x86_64-linux.go-installer -o result-installed
work=$(mktemp -d)
gzip -dc result-installed/usb.img.gz > "$work/usb.img"
nix develop .#boot -c env ACCEL=kvm python3 tests/installed.py "$work/usb.img" --expect-iso example.iso
```

CI uses [the same checks](tests/installed.py) for the updated Linux, Windows and macOS images. `sfdisk` checks GPT integrity and partition types. `fsck.fat -n` and `fsck.exfat -n` check temporary copies of the EFI and data partitions without mounting them. SeaBIOS, OVMF and AAVMF then boot the original image as a USB drive in QEMU snapshot mode. For the Linux image, GRUB must also find the test file `/isos/example.iso`. Omit `--expect-iso example.iso` for the other two images.

### Windows installer (experimental)

**Installation erases the entire disk.** Physical USB hardware is unverified. Use a spare removable USB drive with at least 1 GiB and 512-byte logical sectors. Back up your files, disconnect unrelated removable drives and close applications using the target. Copy the verified `multiboot.exe` from the ZIP or `bin/multiboot.exe` from the Nix build to a local directory outside the target drive.

Run the GUI as administrator, or open an elevated PowerShell session in that directory and run `.\multiboot.exe list`. Check the model, serial and capacity. Substitute the listed disk number for `N` below. For a fresh install, check the identity again before entering the exact erase confirmation:

```powershell
.\multiboot.exe install '\\.\PhysicalDriveN'
```

For an existing Multiboot drive, use `.\multiboot.exe update '\\.\PhysicalDriveN'` instead. Keep the drive connected until the operation finishes. Eject and reconnect it if Explorer has not refreshed the drive letters.

The installer checks the [device descriptor](https://learn.microsoft.com/en-us/windows/win32/api/winioctl/ns-winioctl-storage_device_descriptor), device GUID and geometry on the open physical disk. The built-in Windows PowerShell Storage module supplies boot and system flags and partition information. The installer checks the volume extents, [locks](https://learn.microsoft.com/en-us/windows/win32/api/winioctl/ni-winioctl-fsctl_lock_volume) and dismounts volumes identified by GUID, and holds the handles through the final flush. Close open files before retrying a failed lock.

With Go installed, run `./tests/windows.ps1` from the repository root in elevated PowerShell for the read-only 64 MiB VHD probe. For the write test, first build `nix build .#boot-assets` on Linux and copy all output files into `installer/internal/installer/boot/` in the Windows checkout. Then run `./tests/windows-install.ps1`. The `vhdtest` build tag enables a separate test entry point for a disposable 1 GiB file-backed disk. The production installer rejects virtual disks. CI checks the exFAT file after an update and boots the resulting image under SeaBIOS and OVMF.

### macOS installer

Extract the verified macOS archive and enter its directory, or copy `bin/multiboot` from the appropriate Darwin build to the Mac. Install the trusted binary in a root-owned directory so the GUI can request administrator privileges through `osascript`:

```sh
sudo install -d -o root -g wheel -m 755 /Library/Multiboot
sudo install -o root -g wheel -m 755 ./multiboot /Library/Multiboot/multiboot
/Library/Multiboot/multiboot list
```

`list` uses `ioreg` to show external USB drives marked removable by macOS. Writing requires an APFS system disk and a writable USB drive of at least 1 GiB with 512-byte logical sectors. Check the model, capacity and serial number, back up your files and close applications using the USB drive. Start the GUI as your desktop user:

```sh
/Library/Multiboot/multiboot gui
```

Alternatively, replace `/dev/diskN` with the whole USB drive and use `sudo /Library/Multiboot/multiboot install /dev/diskN` (**erases the entire disk**) or `sudo /Library/Multiboot/multiboot update /dev/diskN` to preserve an existing Multiboot data partition.

The installer excludes the root APFS container and its physical stores. It checks the I/O Registry entry ID across confirmation, `diskutil unmountDisk` and exclusive access to `/dev/rdiskN`. It never forces an unmount. If a volume is busy, close open files and retry. It saves partition boundaries before opening the raw device because macOS can detach the partition driver while writing. Keep the drive connected until the installer finishes and macOS has remounted `MBDATA`.

For integration tests, copy all files from `nix build .#boot-assets` into `installer/internal/installer/boot/` on the Mac. With Go installed, run `./tests/macos-install.sh` from the repository root. The `imagetest` build tag restricts the additional test entry point to a 1 GiB image attached with `hdiutil`. CI tests a busy volume and checks a file on exFAT after updating, then boots the disk with SeaBIOS and OVMF on Linux.

### Graphical installer

The GUI uses [Shirei](https://github.com/hasenj/go-shirei). On Linux it uses native Wayland when `WAYLAND_DISPLAY` is set and X11 otherwise. Use a regular desktop session with `pkexec` on `PATH` and a polkit authentication agent. The GUI requires a root-owned executable and protected parent directories for privilege escalation. From the extracted Linux GUI archive, install the verified binary in a trusted location, then start it as your desktop user:

```sh
sudo install -D -o root -g root -m 755 ./multiboot /opt/multiboot/multiboot
/opt/multiboot/multiboot gui
```

On NixOS, run the native build from the checkout:

```sh
nix run .#installer-linux-amd64 -- gui
```

Back up the drive, disable automount and unmount its partitions before proceeding. Click **Refresh**, select the USB drive and check its path, capacity, model and serial number. **Install** erases the entire drive and requires typing `ERASE /dev/sdX` with the displayed path. **Update** checks the existing layout and preserves the data partition. Authorize the operation when prompted and keep the drive connected until it finishes. If you unplug and reconnect the drive, refresh and select it again.

The GUI checks ownership and permissions on its executable and parent directories before asking polkit to launch the same executable with elevated privileges. The privileged process checks the selected drive's kernel disk sequence number and applies the CLI's disk checks without opening a GUI. A spinner indicates that the operation is in progress.

For a read-only UI preview using simulated drives, run the following from the repository root. The test writes four PNGs to a fresh directory without opening a window or accessing a physical disk.

```sh
export MULTIBOOT_SNAPSHOTS="$(mktemp -d)"
go -C installer test -tags gui -count=1 -run TestShireiScreens ./cmd/multiboot
ls "$MULTIBOOT_SNAPSHOTS"
```

### Update from a checkout

Back up the drive, disable automount and unmount all its partitions. Verify the whole USB disk with `lsblk` as above. Keep the drive connected until the update finishes.

```sh
nix build
sudo ./result/bin/multiboot update /dev/sdX
```

## Engineering priorities

When trade-offs arise, use this order:

1. **Reliability and compatibility.** Protect the source drive, reject invalid mappings and test real boots and installation.
2. **Simplicity and maintainability.** Prefer established tools when they reduce the code and build logic we maintain. Keep the installer self-contained.
3. **Few distribution-specific exceptions.** Use existing startup hooks and media detection. Keep necessary exceptions isolated.
4. **Independence from the ISO's userspace.** Bundle tools privately under `/multiboot` when differing implementations or missing options can break boot.
5. **Binary size.** Measure the cost, but accept a few extra MiB when they improve the higher priorities.

Keep the GRUB sector map, Debian hooks and integration tests. Let the distribution initialize hardware. Reconsider the GRUB patch if maintaining it across upgrades becomes costly. Add a plugin framework only if concrete requirements justify it.

## Virtual DVD (experimental)

On x86-64 UEFI, `grub/linux.cfg` offers EFI DVD first for eligible exFAT images after the Windows and FreeBSD checks. The firmware must recognize the ISO's El Torito EFI partition. The loader must finish reading the DVD before `ExitBootServices()`.

`grub/mbmap.c` walks the exFAT cluster chain once. Linux uses the text map; `grub/mbdvd.c` stores pairs of logical and partition-relative sector offsets. Each read translates 2048-byte DVD blocks into 512-byte sectors on the partition's EFI Block I/O handle and splits requests at extent boundaries. The DVD is read-only. The prototype requires 512-byte source blocks and at most 512-byte I/O alignment.

Use `tests/live.sh` with an eligible ISO and check `guest.log` for `Multiboot: EFI DVD` followed by output from the ISO loader. Verify the desktop or installer in `screen.ppm`.

### FreeBSD via EFI DVD

The main menu recognizes `/boot/kernel/kernel`, `/boot/kernel/geom_nop.ko` and `/sbin/gconcat` together. On x86-64 UEFI, `mbdvd ISO PARTUUID --freebsd` uses the selected ISO on `(loop)` and the same partition-relative sector map as Linux. The adapter assumes the FreeBSD 15.2 amd64 bootonly file layout and library versions. It accepts up to 256 extents aligned to 2048 bytes.

At build time `grub/freebsd/template.py` generates an ISO 9660 skeleton with Rock Ridge permissions, `/etc/rc` and empty directory entries. At boot GRUB fills the entries with tools and libraries from the selected ISO and adds the partition UUID and sector map to `/etc/map`. The bootstrap image is limited to 16 MiB. Only the virtual DVD view redirects `/COPYRIGHT` to that image and appends settings to `/boot/loader.conf` (both settings and original configuration must fit one sector).

FreeBSD loads the bootstrap as `md0`. Its startup script waits for the GPT partition, creates a `gnop` device with 100% write failure per extent and joins multiple devices using transient `gconcat create`. `reboot -r` switches the running kernel to the original ISO. These devices do not protect the underlying USB disk from direct writes. Never select the boot stick as the install target.

Run `nix develop -c python3 -Wignore::SyntaxWarning tests/freebsd.py /absolute/path/FreeBSD-15.2-RELEASE-amd64-bootonly.iso` with a verified image. The test checks the serial log for the mapped root device and installer welcome message on both contiguous and fragmented exFAT.

### Linux via EFI DVD

After ISO selection, `grub/linux.cfg` marks the first available method as recommended and waits for input. `grub/modules.cfg` finds optional drivers for both mapped methods. For DVD it sets `mb_identify=yes` and calls `mbdvd` with `--overlay=combined`. Assisted and Native are independent choices because GRUB cannot retry after the kernel takes over.

GRUB supplies `multiboot.cpio`, `dvd.cpio`, the extent table, partition UUID and ISO path. The virtual DVD redirects matching primary ISO 9660 records to the original archive plus the supplement. Joliet, UDF and separate El Torito FAT copies remain unchanged. The ISO loader controls the boot menu and kernel command line.

The overlay scanner searches the primary ISO 9660 directory tree for file names beginning with `initrd` or `initramfs` or ending in `-initrd` or `_initrd` and checks the first sector for newc, gzip, xz, zstd or LZ4 magic. The scan allows eight directory levels including root, 4096 sector reads and up to 32 matching entries. Only single extents, absolute paths up to 87 bytes, 2048-byte blocks and directories up to 1 MiB are supported. If any target fails validation, GRUB stops before registering the DVD. Compression alone cannot prove that a file contains `/init`.

Each matching directory entry gets a separate virtual range, including aliases in the same sector. All ranges share the supplement in memory. Reads substitute the selected archive's path in the identity field. Early init mounts the primary tree with `norock,nojoliet` so it can resolve that name even when Rock Ridge supplies a different spelling. This assumes the loader selects one matching initramfs per boot.

In directories without a recognized initramfs, the scanner groups two to eight files of 4–512 MiB. It looks for the x86 boot signature and `HdrS` alongside exactly one supported archive, regardless of either filename. It probes at most 32 additional first sectors (64 KiB) per ISO within the existing scan budget. This is a heuristic: an unrelated compressed file can match, and archives in separate directories can be missed.

GRUB looks for a unique `dm-mod.ko` or `dm-mod.ko.xz` in `/lib/modules`, `/usr/lib/modules` or a `/boot/modloop-*` module image, or an architecture-matched `md-modules` udeb in the Linux package pool. Multiple sources disable supplementation. GRUB supplies the candidate before boot; PID 1 first tries the guest's own drivers and loads the supplement only if the kernel lacks Device Mapper. The udeb extractor uses the running kernel release. Debian Installer still needs its media rule. The modloop and udeb cases were verified in QEMU; loose module trees and XZ-compressed loose modules remain unverified.

`--overlay=combined` requires `mb_identify=yes`. It installs the LoadFile2 observer even when the automatic scan finds overlays. A successful scan with no matches leaves just LoadFile2 active. Invalid layouts and scan errors still abort before DVD registration.

The guest's `expected initrd` line identifies the route:

- `overlay /path`: the loader used the virtual file directly.
- `checked /path`: LoadFile2 returned a buffer ending in the complete supplement, including a known overlay identity. The callback changes only the diagnostic tag and returns the actual size. The size query reserves space for a possible second supplement.
- SHA-256 and byte count: the callback appended the supplement. Recovery needs an exact file match on the original ISO.

Keep LoadFile2 available. On Arch `ARCH_202612`, GRUB detected `/arch/boot/x86_64/initramfs_linux.img`, but the kernel never ran the supplemental init and media discovery failed. The El Torito FAT image contains a separate 85557704-byte `arch/boot/x86_64/initramfs-linux.img`. Patching ISO 9660 records cannot redirect reads of that copy. The same ISO reached the root shell with the default dynamic LoadFile2 test. A successful scan alone cannot select the boot method.

One EFI binary reached Ubuntu Server 24.04.5 language selection (`checked`), the Arch root shell (SHA-256) and Fedora Server 45 language selection (`overlay`). A separate Debian Netinst 13.8 run with `TEST_SECOND_ENTRY=yes` reached the text installer (`checked`).

Only a final, intact supplement is recognized. A loader that appends more archives after the overlay or transforms the buffer can still defeat identification and recovery. Use trusted test images only.

The QEMU/KVM matrix used original x86-64 menus. In addition to the three routes above, `checked` reached Alpine 3.25.1 login, Debian Live 13.8 and NixOS Minimal 27.05 shells, Ubuntu Server 24.04.5 HWE and 26.04.1 language selection, and Ubuntu Mini 26.04 network discovery (no NIC). FireISO 2.0.0 reached its desktop via automatic `overlay` despite two preceding microcode files.

`initrd/early-init` runs as PID 1. It probes storage by partition UUID, uses the same read-only mapper and Debian helper as Assisted, and mounts the ISO. `initrd/read-init.c` uses static libarchive to skip microcode prefixes and recover a regular `/init` or symlink. A missing match or failed recovery stops with a reboot hint. Only boot trusted images.

Negative controls: removing `LIVE_MEDIA` left Debian Live unable to find its filesystem. Omitting the Device Mapper coldplug rule left Fedora waiting for stage 2. Without their respective module supplements, Alpine and Debian Installer failed to open `/dev/mapper/control`. Debian Installer also needs the `ID_CDROM` rule for media discovery.

`tests/check.py` boots a separate GRUB from an El Torito image with 102 extents. It verifies both the callback and overlay routes, restores the original init, checks both devices are read-only and hashes the entire mapping.

For live tests, run `nix develop -c tests/live.sh /absolute/path/image.iso` and inspect `screen.ppm`. Use `--dvd`, `--assisted` or `--native` before the ISO path to send a shortcut. Add `--debian-netinst` after the method for Debian Installer and verify **Detect network hardware**; language selection alone can miss media discovery failures. Repeat with `TEST_SECOND_ENTRY=yes` for the text installer.

## Build and test

The [CI workflow](.github/workflows/check.yml) selects jobs from the [changed paths](tests/ci_changes.py). Pushes compare the previous tip with the new one; pull requests compare against the merge base. Platform-specific installer changes run that platform's tests. Shared installer changes cover all three. README and license changes run the portable Linux VM and package checks because both files ship in the archive. Development notes alone skip builds. Tags, releases, unknown inputs and unavailable diffs select all checks.

On pushes and pull requests, `linux-install` builds the boot files once and shares them with the selected Windows, macOS and GRUB tests. For releases, `build-boot-assets` runs in parallel on a separate runner and `reproducibility` compares its SHA-256 checksums with the files from `linux-install`. The portable build checks the embedded boot files. `package-installers` checks the README and license in every archive and runs the two Linux x86-64 downloads on Ubuntu without Nix.

Each platform's `*-install` job includes its disk safety checks and uploads the updated disk for its own `*-boot` job. If a boot fails, the job saves the serial log as `linux-boot-log`, `windows-boot-log` or `macos-boot-log`. A tagged release requires all three boot jobs, `grub-tests`, `reproducibility` and `package-installers` to pass.

Only `linux-install` restores the GitHub Actions Nix cache. Its key is the Nix store path of `.#ci-dependencies`, which groups the patched BIOS and EFI GRUB builds, the initramfs and the WinPE launcher. Changes to their Nix inputs select a new key. Only pushes to `main` populate the cache after the VM tests pass. Tag builds skip it. The unsigned import is restricted to that local cache and the requested dependency closure. Firmware images, installers and test results are rebuilt on fresh runners.

`nix build .#bios` builds GRUB for `i386-pc`. The [embedding script](grub/embed.py) sets the boot sector and contiguous core block list for the BIOS partition at LBA 2048. The core opens `BIOS.TAR` on the EFI partition for modules, the shared GRUB menu and the supplemental initramfs. The Windows module requires x86-64 UEFI. For a BIOS live test, prefix the Linux live test command below with `FIRMWARE=bios`.

`flake.lock` pins nixpkgs. GRUB's `grub-mkstandalone` embeds [grub.cfg](grub.cfg) in the removable boot file. No local GRUB installation is needed. For `BOOTX64.EFI`, Nix builds GRUB from source with the [Linux](grub/mbconfig.c) and [Windows](grub/mbwindows.c) modules. It embeds the pinned nixpkgs build of iPXE wimboot and a [WinPE launcher](windows/setup.c) cross-compiled with MinGW-w64. The EFI file embeds one supplemental CPIO archive built from [initrd](initrd) with musl. Inspect it with `nix build .#initrds` and `cpio -it < result/multiboot.cpio`. The development shell includes util-linux, udev tools, dosfstools, exfatprogs and mtools. QEMU, OVMF, xorriso and the checksum-pinned Python FATtools wheel are for tests only.

The [exFAT patch](grub/extents.patch) lets GRUB report data runs through its read hook without reading the ISO payload. Only the patched exFAT driver supports this use of a null buffer. Review both contiguous and FAT-chain reads when updating GRUB. [mbmap.c](grub/mbmap.c) exposes `(proc)/multiboot.map` while the assisted menu runs. Each line contains a partition-relative start sector and sector count in 512-byte units. GRUB's `newc` loader passes the map to Linux at boot, so it is absent from the static CPIO archive.

All UEFI builds use the same GRUB patches, Linux menu and initramfs sources. `BOOTIA32.EFI` combines i386-efi GRUB (`nix build .#ia32Grub`) with the same amd64 helpers as `BOOTX64.EFI`. Set `FIRMWARE=ia32` to run `tests/boot.sh` with QEMU's bundled IA32 firmware on a 64-bit x86 CPU.

For `BOOTAA64.EFI`, Nix cross-compiles GRUB's target modules and static Linux helpers on x86-64. The GRUB host utilities and CPIO packaging run on the build host. Build the ARM64 components separately with `nix build .#armGrub` or `nix build .#armInitrds`. The QEMU tests also need the pinned ARM64 kernel, BusyBox and AAVMF from the Nix cache or an ARM64 builder.

`tests/check.py` boots minimal Linux ISOs twice each on IA32 UEFI (amd64 kernel) and ARM64 UEFI. Native boot must reach BusyBox. The test initramfs supplies a minimal `modprobe` for storage and Device Mapper. Its `/init` expects the mapping to exist without udev or distribution startup hooks. The amd64 guest checks that Linux reports 32-bit EFI firmware. Each guest checks that the data partition and mapping are read-only and hashes the entire mapped device. The host compares the digest with the original ISO.

The synthetic tests use KVM for x86 and QEMU software emulation for ARM64. For each firmware (SeaBIOS, OVMF and AAVMF), `tests/check.py` boots the first ISO from removable xHCI USB storage through menu selection. The remaining menu and sector-map cases attach the same disk layout via VirtIO. This keeps OVMF USB enumeration failures isolated to the USB test. Live boots still use USB. On failure, CI saves serial and QEMU output in `grub-boot-log`. Set `BOOT_LOG` to an absolute file path to collect the same output locally.

To check a fragmented ISO crossing the 4 GiB boundary, use a temporary filesystem that supports sparse files and append `--large` to the `tests/extents.py` command.

The supplemental archive carries static BusyBox, util-linux (`blkid`, `blockdev`) and LVM2 (`dmsetup`) under `/multiboot/bin`. Only Multiboot scripts use this private search path. The static nixpkgs LVM2 package normally installs just the library, so [the build](initrd/default.nix) also builds upstream's `dmsetup.static` target. When updating LVM2, boot NixOS to check that udev still discovers the mapped ISO by label.

The installer VM in `nix flake check` extracts the mapping script and tools from the actual CPIO archive. It checks invalid maps, rollback after a conflicting device path, read-only access, noncontiguous ranges and preservation of an existing mapping. The optional Debian test also checks that the installer mounted the mapped ISO read-only before partitioning.

```sh
nix build .#efi
(cd result && sha256sum -c SHA256SUMS)
nix build .#efi --rebuild
nix build .#portable -o result-portable
nix develop -c python3 -Wignore::SyntaxWarning tests/extents.py
nix develop -c python3 tests/check.py
nix flake check -L
```

The rebuild asks Nix to compare outputs on this machine. Release CI checks the BIOS and EFI boot files across two runners. The menu test creates synthetic ISOs, executes their GRUB configurations and checks removal. Installer tests require KVM. The portable test extracts the archive into a chroot with no Nix store in a disposable VM and checks exFAT installation, updates and safe rejection of legacy drives. The archive's `licenses/` directory contains installer dependency notices; their sources are in `sources/installer/` in `upstream-sources.tar.gz`.

For a live test, supply a verified ISO and allow space for three copies plus overhead. `nix develop -c tests/live.sh /absolute/path/image.iso` runs a fresh VM without internal disks or networking. Inspect `screen.ppm` and `guest.log` in the printed directory; timed key presses may need adjustment. Remove the scratch directory after review.

For repeated `live.sh` runs, choose a private `TEST_USB_CACHE` directory on the same reflink-capable filesystem as `TMPDIR`. The first run keeps one USB image per ISO. Later runs clone it (`cp --reflink=auto`, full copy if unsupported), refresh BIOS and EFI boot files and keep the original GPT and exFAT partition. QEMU still uses a snapshot. The cache key uses file metadata for the ISO, `data.py` and `image.sh`; it does not verify contents. Omit the variable for a fresh image and new partition IDs. Old cache entries persist until manually removed.

For Debian 13 Netinst, run `nix develop -c tests/live.sh --debian-netinst /absolute/path/image.iso`. The test accepts the graphical installer's language, country and keyboard defaults. Check the screenshot for “Detect network hardware”. This means the installer passed media detection and loaded additional components. The VM has no Ethernet card.

For an optional offline installation test, use a verified Debian 13 amd64 Netinst ISO, KVM and a temporary directory on a filesystem that supports sparse files. Allow several GiB of free space. Run `nix develop -c python3 tests/debian.py /absolute/path/image.iso`. This test is separate from `nix flake check` and downloads no installation media.

The test replaces the GRUB menu in a temporary ISO copy with a serial text install entry. The [preseed file](tests/preseed.cfg) lives on the virtual USB drive's EFI partition and authorizes automatic partitioning of the VM's blank `/dev/vda`. Use it only in the disposable VM. QEMU has 1.5 GiB RAM, a sparse 32 GiB target and no network. The test checks the media mount, waits for shutdown, then boots the target with the same UEFI variables and no USB device. It requires a serial login prompt. The disk images are temporary; the test prints the serial log path for diagnosis.

To test a local Windows image, run `nix develop -c tests/live.sh --windows /absolute/path/windows.iso`. This uses a temporary exFAT image, 6 GiB guest RAM, no target disk and one Enter key press. Set `BOOT_SECONDS=180` before the command on slow hosts. Inspect `screen.ppm` for the setup screen; a successful QEMU exit alone does not establish a successful boot.

## Release process

Before tagging, review the test results and limitations, update [COMPATIBILITY.md](COMPATIBILITY.md), check the [download instructions](README.md#prepare-a-drive) and verify dependency versions and licenses against `flake.lock`. Choose an unused `vX.Y.Z` version and a commit containing the [release workflow](.github/workflows/check.yml).

Choose one of these release methods:

- **GitHub web UI:** Open **Releases → Draft a new release**, create the tag on the desired commit, enter the title and notes, then click **Publish release**. The release is public immediately. CI attaches the files after the checks pass, keeping your title and notes.
- **Tag only:** Optionally include `releases/vX.Y.Z.md` in the commit. Push the tag to GitHub. After the checks pass, CI creates a public release using that file or GitHub-generated notes.

Check the **Build and boot** run in Actions. The release job uploads the seven [installer archives](README.md#prepare-a-drive), `upstream-sources.tar.gz` and `SHA256SUMS`. CI verifies that the installer includes the tested BIOS and UEFI boot files. Rerunning the job replaces files with the same names. Verify the downloads using the README instructions.

## Licensing and sources

Multiboot is licensed under [GPL-3.0-or-later](LICENSE). The tagged source includes the local GRUB modules, helper programs and build instructions. `nix build .#sources` produces the upstream source archive with original license notices. For v0.1.0 it includes GRUB 2.14 (GPL-3.0-or-later), wimboot 2.9.0 and libexfat 1.4.0 (GPL-2.0-or-later), e2fsprogs 1.47.4 (see its `NOTICE` for component terms) and musl 1.2.6 (MIT; see `COPYRIGHT`). The pinned [nixpkgs tree](https://github.com/NixOS/nixpkgs/tree/a70507a5bf7d2cf17e49402ec3da4471a4d2867d) supplies packaging patches and toolchain definitions.
