# Multiboot

Boot Linux ISOs on x86-64 (UEFI or legacy BIOS) and ARM64 (UEFI, experimental) using the same USB drive. Experimental Windows 11 Setup requires x86-64 UEFI and exFAT. Once the drive is prepared, use any file manager to add or remove images. The target needs no installed OS. See [test results](COMPATIBILITY.md) before relying on it.

Use a removable USB drive of at least 1 GiB with 512-byte logical sectors. The installer creates three GPT partitions and uses the remaining space after the two boot partitions for `MBDATA`. Older two-partition prototypes require a backup and a fresh installation. Secure Boot and 32-bit-only CPUs are unsupported. Some older BIOS implementations cannot boot GPT USB drives.

![Multiboot installer on Linux with an example USB drive selected and the Install and Update buttons enabled](installer.png)

## Multiboot and Ventoy compared

Both tools let you copy ISOs to a prepared drive and choose one at boot. Multiboot lists `.iso` files in `/isos/` and all its subfolders. [Ventoy](https://www.ventoy.net/en/index.html) searches all folders and subfolders on the data partition by default and lets you configure where it looks.

| Feature | Multiboot | Ventoy |
| --- | --- | --- |
| Installer platforms | [Linux and macOS](DEVELOPMENT.md#go-installer) (x86-64 and ARM64), [Windows](DEVELOPMENT.md#windows-installer-experimental) (x86-64, experimental) | [Windows and Linux](https://www.ventoy.net/en/doc_start.html) |
| Installer interfaces | Combined GUI and CLI; static CLI also available on Linux | GUI and CLI |
| Bootable files | Linux ISOs; standalone EFI applications and UKIs (x86-64 and ARM64 UEFI); experimental FreeBSD 15.2 bootonly and Windows 11 Setup ISOs | ISO, WIM, IMG, VHD, VHDX and EFI files |
| Architectures | x86-64 UEFI (Linux, FreeBSD and Windows 11 Setup); IA32 UEFI on x86-64 CPUs and ARM64 UEFI (experimental, assisted and native Linux boot) | x86-64, IA32, ARM64 and MIPS64EL UEFI |
| Legacy BIOS | Linux only | Supported |
| Secure Boot | Unsupported | [IA32 and x86-64 UEFI](https://www.ventoy.net/en/doc_secure.html) |
| Partition layout | GPT with exFAT data partition | MBR or GPT with exFAT by default and other filesystem options |

### Why choose Multiboot?

- **Native macOS support.** Prepare and update drives directly on [Apple Silicon and Intel Macs](DEVELOPMENT.md#macos-installer) without a virtual machine or a Linux live system.
- **Boot files you can inspect and rebuild.** Multiboot keeps no precompiled boot loaders in this repository. Nix builds the boot files from source using [pinned dependencies](flake.lock).
- **Reproducible boot files.** For releases, two [CI jobs](.github/workflows/check.yml) independently build the UEFI and BIOS boot files. A third job compares their SHA-256 checksums.
- **A self-contained Linux installer.** A [single static executable](DEVELOPMENT.md#go-installer) handles partitioning, formatting and installation without external disk utilities or filesystem mounts.

## Prepare a drive

Choose a [release download](https://github.com/sj14/multiboot/releases) for the computer preparing the drive. All installers include the same four boot loaders. For example, an x86-64 PC can prepare a drive for an ARM64 UEFI machine.

| Host | GUI and CLI in one executable | Static CLI only |
| --- | --- | --- |
| Linux x86-64 | `multiboot-linux-x86_64-gui.tar.gz` | `multiboot-linux-x86_64.tar.gz` |
| Linux ARM64 | `multiboot-linux-arm64-gui.tar.gz` | `multiboot-linux-arm64.tar.gz` |
| Windows x86-64 | `multiboot-windows-x86_64.zip` | — |
| macOS Intel | `multiboot-macos-x86_64.tar.gz` | — |
| macOS Apple Silicon | `multiboot-macos-arm64.tar.gz` | — |

The combined installer opens the GUI without arguments in a desktop session. Pass `list`, `install` or `update` to use the CLI, including over SSH. On Linux the combined installer requires glibc even for CLI commands. Choose the static CLI for Alpine Linux or a minimal rescue system.

Download your archive and `SHA256SUMS` from the same trusted release. Verify the archive before extraction. Checksums detect corruption; trust in the release depends on GitHub and the publisher. Follow the platform instructions for [Windows](DEVELOPMENT.md#windows-installer-experimental), [macOS](DEVELOPMENT.md#macos-installer) or the [Linux GUI](DEVELOPMENT.md#graphical-installer).

### Linux CLI

Use an empty, private directory on a filesystem that allows execution. Keep the extracted directory protected from other users: you will run its contents as root. The example uses the static x86-64 archive. Substitute your archive and directory names as needed. Check that the selected archive reports `OK` before extracting it.

```sh
sha256sum --check --ignore-missing SHA256SUMS
```

```sh
tar -xzf multiboot-linux-x86_64.tar.gz
cd multiboot-linux-x86_64
```

For a previously prepared drive, skip to [Update](#update).

**Initial installation erases the entire selected disk.** Back it up, disconnect unrelated removable drives, disable automount and unmount all partitions on the target. Use a normal host session. Only removable USB disks named `/dev/sdX` are supported. Check the model, serial, size and mount points:

```sh
./multiboot list
```

The exFAT filesystem lets you manage ISOs from Linux, Windows and macOS.

Replace `/dev/sdX` with the whole USB disk. Verify the displayed identity before confirming. Keep the drive connected until the command finishes.

```sh
sudo ./multiboot install /dev/sdX
```

Continue with **Boot an EFI application or Unified Kernel Image (UKI)** or **Boot an ISO**.

## Boot an EFI application or Unified Kernel Image (UKI)

Use x86-64 or ARM64 UEFI with Secure Boot disabled. Verify the file against the publisher's checksums or signatures first. EFI applications run with full access to the machine.

Copy the file anywhere under `MBDATA/efi/`, for example `MBDATA/efi/Talos/metal-amd64-uki.efi`. On an updated drive, create the folder if missing. Use the same filename rules as for ISOs. Eject safely, boot the USB drive and select the file matching your firmware architecture. The menu lists both architectures and accepts any capitalization of `.efi`.

GRUB starts the application directly without additional arguments. Applications that need other files may fail if the firmware cannot read exFAT.

## Boot an ISO

**IA32 UEFI (experimental):** On devices with 32-bit UEFI and a 64-bit x86 CPU, choose an amd64 Linux ISO whose kernel supports EFI mixed mode (`CONFIG_EFI_MIXED=y`). Both assisted and native boot are available. CPUs limited to 32 bits and Windows Setup on IA32 UEFI are unsupported.

**ARM64:** Choose an ARM64 Linux ISO on a generic ARM64 UEFI machine. The menu lists images for all architectures. A Mac with Apple Silicon can prepare the drive, but booting it on Apple Silicon is unsupported.

1. Verify the ISO against its publisher's checksums or signatures. Selecting an image runs code from it with full access to the machine.
2. Copy the file anywhere under `MBDATA/isos/`, for example `MBDATA/isos/Linux/Ubuntu/Ubuntu LTS.iso`. The boot menu shows the full path. The `.iso` extension is case-insensitive, so `ubuntu.iso`, `ubuntu.ISO` and `ubuntu.Iso` all work. Use only ASCII letters, digits, spaces, dots, underscores, `+` and `-` in folder and file names. Eject safely.
3. On a machine with Secure Boot disabled, select the USB drive in the firmware boot menu. Choose the ISO. For Linux, press Enter to use the recommended boot method or select another method. Choose an entry in the ISO menu.

GRUB scans the directory on each boot. EFI DVD and Assisted boot make the USB data partition read-only for the session. Keep the drive connected. See [boot methods and limitations](COMPATIBILITY.md) if an image fails to start.

**FreeBSD (experimental):** On x86-64 UEFI with exFAT, select the FreeBSD 15.2 amd64 bootonly ISO directly from the main menu. Multiboot detects it by its contents and loads a small startup environment from the ISO. The installer reads the ISO from the USB drive. Keep the drive connected and choose a different disk as the installation target. Other FreeBSD versions may use incompatible libraries.

**Linux boot methods:** EFI DVD (**d**) runs the ISO’s EFI loader and is the first choice on x86-64 UEFI when detected. On BIOS, IA32 UEFI and ARM64 UEFI, Assisted (**a**) is first when available. Native (**n**) uses the ISO’s own media discovery. If boot hangs or Linux cannot find its media, reboot, select the same ISO and try the next method. EFI DVD has been tested in virtual machines only.

## Windows 11 Setup (experimental)

Choose the **UEFI** entry for the USB drive in the firmware boot menu. Copy a trusted Windows x64 installation ISO into `/isos/` just like a Linux ISO. Select it from the menu and keep the drive connected. No separate extraction step or Microsoft files in this repository are required.

The tested German Windows 11 image reached Setup, and DISM read the edition list from the mounted ISO. A complete installation, Secure Boot and physical hardware have not been tested. See [Windows boot details](COMPATIBILITY.md#windows-setup).

## Update

**Older ext4 drives:** The updater refuses these drives. To migrate, back up all files and verify the backup before performing a fresh installation. Restore your files afterwards.

Updating the boot loaders adds missing IA32 and ARM64 UEFI files and preserves your files on MBDATA and the existing filesystem. Keep the drive connected and the computer powered on until the update finishes. An interrupted update can leave the drive unbootable.

Download, verify and extract the new release [as above](#prepare-a-drive). Back up the drive, disable automount and unmount all its partitions. From the extracted directory, identify the USB disk:

```sh
./multiboot list
```

Replace `/dev/sdX` with the whole USB disk after checking its model, serial number and size:

```sh
sudo ./multiboot update /dev/sdX
```

See [DEVELOPMENT.md](DEVELOPMENT.md) for developer documentation. Multiboot is licensed under [GPL-3.0-or-later](LICENSE).
