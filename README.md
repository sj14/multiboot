# Multiboot

Boot Linux ISOs on x86-64 (UEFI or legacy BIOS) and ARM64 (UEFI, experimental) using the same USB drive. Experimental Windows 11 Setup requires x86-64 UEFI and exFAT. Once the drive is prepared, use any file manager to add or remove images. The target needs no installed OS. See [test results](COMPATIBILITY.md) before relying on it.

Use a removable USB drive of at least 1 GiB with 512-byte logical sectors. The installer creates three GPT partitions and uses the remaining space after the two boot partitions for `MBDATA`. Older two-partition prototypes require a backup and a fresh installation. Secure Boot and 32-bit-only CPUs are unsupported. Some older BIOS implementations cannot boot GPT USB drives.

## Multiboot and Ventoy compared

Both tools let you copy ISOs to a prepared drive and choose one at boot. Multiboot looks only in `/isos/`, so you can keep other ISOs elsewhere on the drive without adding them to the boot menu. [Ventoy](https://www.ventoy.net/en/index.html) scans all folders by default and lets you configure where it looks.

| Feature | Multiboot | Ventoy |
| --- | --- | --- |
| [Drive preparation](https://www.ventoy.net/en/doc_start.html) | Linux x86-64; [ARM64 from source](DEVELOPMENT.md) | Windows or Linux, graphical or command line |
| Bootable files | Linux ISOs and experimental Windows 11 Setup ISOs | ISO, WIM, IMG, VHD, VHDX and EFI files |
| UEFI (x86-64) | Linux and Windows 11 Setup | Supported |
| Legacy BIOS | Linux only | Supported |
| Other architectures | ARM64 UEFI, assisted and native Linux boot | IA32, ARM64 and MIPS64EL UEFI |
| Secure Boot | Unsupported | Supported on 32-bit and 64-bit x86 UEFI |
| Partition layout | GPT with exFAT data partition | MBR or GPT with exFAT by default and other filesystem options |

### Why choose Multiboot?

- **Boot files you can inspect and rebuild.** Multiboot keeps no precompiled boot loaders in this repository. You can build GRUB, wimboot and the Multiboot helpers from source using [pinned dependencies](flake.lock).
- **Reproducible boot files.** For releases and changes to the boot code, two [CI jobs](.github/workflows/check.yml) independently build the UEFI and BIOS boot files and compare their SHA-256 checksums. CI also checks that the portable Linux archive contains the expected boot files, README and license.
- **Updates that preserve your files.** The updater checks the drive layout before writing. [Automated tests](tests/installer.nix) verify that the entire data partition stays byte-for-byte identical after an update.

## Prepare a drive

Use an x86-64 Linux host with kernel support for exFAT. The archive contains a static Go CLI with all three boot loaders embedded. No package installation or network connection is needed after downloading.

Download `multiboot-linux-x86_64.tar.gz` and `SHA256SUMS` from the same trusted [GitHub release](https://github.com/sj14/multiboot/releases). Use an empty, private directory on a filesystem that allows execution. Keep the extracted directory protected from other users: you will run its contents as root. Verify that the archive reports `OK` before extracting it. Checksums detect corruption; trust in the release depends on GitHub and the publisher.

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
./bin/lsblk -o NAME,MODEL,SERIAL,SIZE,TRAN,RM,MOUNTPOINTS
```

The exFAT filesystem lets you manage ISOs from Linux, Windows and macOS.

Replace `/dev/sdX` with the whole USB disk. Verify the displayed identity before confirming. Keep the drive connected until the command finishes.

```sh
sudo ./multiboot install /dev/sdX
```

Continue with **Boot an ISO**.

## Boot an ISO

**ARM64:** Use a generic ARM64 UEFI machine and an ARM64 Linux ISO. As on x86, press Esc at the three-second prompt to skip assisted boot. The menu lists all ISOs regardless of architecture. Choose the matching image. Windows Setup on ARM64 and Apple Silicon are unsupported.

1. Verify the ISO against its publisher's checksums or signatures. Selecting an image runs code from it with full access to the machine.
2. Copy the file to `MBDATA/isos/` directly. Use a simple name such as `ubuntu.iso` with a lowercase extension and no spaces. Use only ASCII letters, digits, dots, underscores, `+` and `-`. Eject safely.
3. On a machine with Secure Boot disabled, select the USB drive in the firmware boot menu. Choose the ISO. If prompted, wait three seconds for assisted boot or press Esc for native boot. Choose an entry in the ISO menu.

GRUB scans the directory on each boot. Assisted boot makes the USB data partition read-only for the session. Keep the drive connected. See [boot methods and limitations](COMPATIBILITY.md) if an image fails to start.

## Windows 11 Setup (experimental)

Choose the **UEFI** entry for the USB drive in the firmware boot menu. Copy a trusted Windows x64 installation ISO into `/isos/` just like a Linux ISO. Select it from the menu and keep the drive connected. No separate extraction step or Microsoft files in this repository are required.

The tested German Windows 11 image reached Setup, and DISM read the edition list from the mounted ISO. A complete installation, Secure Boot and physical hardware have not been tested. See [Windows boot details](COMPATIBILITY.md#windows-setup).

## Update

**Older ext4 drives:** The updater refuses these drives. To migrate, back up all files and verify the backup before performing a fresh installation. Restore your files afterwards.

Updating the boot loaders adds ARM64 UEFI support and preserves your ISOs and the existing filesystem. Keep the drive connected and the computer powered on until the update finishes. An interrupted update can leave the drive unbootable.

Download, verify and extract the new release [as above](#prepare-a-drive-without-nix). Back up the drive, disable automount and unmount all its partitions. From the extracted directory, identify the USB disk:

```sh
./bin/lsblk -o NAME,MODEL,SERIAL,SIZE,TRAN,RM,MOUNTPOINTS
```

Replace `/dev/sdX` with the whole USB disk after checking its model, serial number and size:

```sh
sudo ./multiboot update /dev/sdX
```

See [DEVELOPMENT.md](DEVELOPMENT.md) for developer documentation. Multiboot is licensed under [GPL-3.0-or-later](LICENSE).
