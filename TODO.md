# Multiboot feature ideas

This is an initial brainstorming list inspired by a comparison with Ventoy.
No feature or release date is committed. We may change, combine, postpone or
drop any of these ideas, including those in the first section.

Estimates are rough person-hours or person-days for implementation and basic
tests. They exclude extensive hardware testing and ongoing maintenance.
Some items overlap, so adding the estimates would overstate the work.

## Boot menu and file handling

| Feature | Estimated effort |
| --- | ---: |
| Recognize `.iso` extensions regardless of case, including `.ISO` and `.Iso` | 1–2 hours |
| Ignore macOS metadata files such as `._ubuntu.iso` | < 1 hour |
| Explain where to copy images when no ISOs are found | < 1 hour |
| Omit the `/isos/` prefix from menu entries | < 1 hour |
| Show image sizes | 1–3 hours |
| Show CPU architecture and boot mode (UEFI or BIOS) | < 1 hour |
| Show the Multiboot version in the boot menu | 1–2 hours |
| Add reboot and power-off actions | < 1 hour |
| Open firmware settings on supported UEFI systems | < 1 hour |
| Launch standalone EFI applications from `/efi/` via GRUB chainloading | 2–5 hours |
| Discover ISOs one directory level below `/isos/`, keeping folder names visible | 3–6 hours |
| Support spaces in ISO filenames across GRUB, Linux initramfs and Windows Setup | 0.5–1 day |
| Sort images alphabetically | 0.5–1 day |
| Offer assisted and native boot in a submenu | 0.5–1 day |
| Configure a default image, timeout and boot mode via an optional `/multiboot.conf` | 0.5–1 day |
| Add a graphical GRUB theme | 1–2 days |

## Verification and installer

| Feature | Estimated effort |
| --- | ---: |
| Verify an ISO against a companion `.sha256` file from the boot menu | 2–5 hours |
| Verify ISO checksums from the installer CLI | 0.5–1 day |
| Show the installed Multiboot version in the GUI and CLI | 0.5–1 day |
| Add `multiboot verify` to check the partition layout and installed BIOS and UEFI boot files | 1–2 days |
| Extend `verify` to check data filesystem health and compare installed and bundled versions | 1–3 days |
| Add `multiboot inspect` to identify ISO format, architecture, GRUB configuration and likely boot methods | 2–4 days |

Checksum verification can detect copy errors. A checksum stored alongside an
ISO cannot establish its authenticity on its own. Likewise, `inspect` can
estimate compatibility; only a boot test can confirm it.

## Windows and compatibility testing

| Feature | Estimated effort |
| --- | ---: |
| Support unattended Windows Setup with `Autounattend.xml` | 1–3 days |
| Offer an opt-in bypass for Windows 11 hardware checks | 0.5–1 day |
| Generate a versioned compatibility matrix from automated boot tests, including architecture, boot mode and last test date | 2–5 days for existing tests |

## Larger ideas to revisit

These are order-of-magnitude estimates. Each needs a narrower scope before
we can estimate it reliably.

| Feature | Estimated effort | Main uncertainty |
| --- | ---: | --- |
| Recursive ISO discovery beyond one subdirectory level | 1–3 days | Scan time and menu navigation on large drives |
| Secure Boot | Weeks to months | Signing, trust chain, shim review and maintenance |
| Persistent Linux live sessions | 1–2 weeks for one distribution | Distribution-specific initramfs integration |
| VHD/VHDX boot | Weeks to months | OS support for accessing the virtual disk after boot |
| Generic raw IMG boot | Weeks to months | Virtual block devices and firmware compatibility |
| NTFS data partition | 1–3 weeks | Filesystem support across installation and boot phases |
| Initial installation that preserves existing data | Weeks to months | Safe partition resizing, recovery and data-loss testing |
| MBR partition layout | 1–3 weeks | Installer, updater and BIOS compatibility tests |
| General-purpose plugin system | Weeks to months | Interface design, compatibility and maintenance |
| IA32 UEFI support | 1–3 weeks | Bootloader builds and compatible test systems |
| MIPS64EL UEFI support | Several weeks | Toolchain, firmware and hardware availability |
