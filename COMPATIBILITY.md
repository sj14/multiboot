# Compatibility

Tests use QEMU x86-64, OVMF, a single emulated USB drive, no network and no internal disk. A successful test means the live environment or installer started. It does not cover installation to disk, persistence, real hardware or other versions.

| Image | Data filesystem | Boot method | Result |
| --- | --- | --- | --- |
| NixOS Minimal 27.05pre1153835.c4761e97a7a1 | ext4 | ISO `EFI/BOOT/grub.cfg` | Failed: timed out waiting for the ISO volume label |
| Debian Live 13.8.0 Standard amd64 | ext4 | ISO `loopback.cfg` | Passed: live user's shell |
| Ubuntu 24.04.5 Live Server amd64 | ext4 | ISO `loopback.cfg` | Passed: installer language selection |
| Ubuntu 24.04.5 Live Server amd64 | exFAT | ISO `loopback.cfg` | Failed in initramfs: `Could not find the ISO /isos/ubuntu.iso` |

## Checksums (SHA-256)

```text
becf3421eb08a4f1aa53787cb0a300534796947922a1cb088772341119e6b293  nixos-minimal-27.05pre1153835.c4761e97a7a1-x86_64-linux.iso
fc9822eea307a45ad3ff0ab4649c977658710c681cadbf2ae5efef4347c67394  debian-live-13.8.0-amd64-standard.iso
97f3d7ffb032c3eb3b23d2c8be9cc76e60c2c1f2c0146ba5ba9fe01cafae0fd8  ubuntu-24.04.5-live-server-amd64.iso
```

Ubuntu's `scripts/casper-helpers` in the tested initramfs restricts its ISO search to a list of filesystems that includes ext4 and excludes exFAT. GRUB can still read exFAT and load the kernel and initramfs.

Synthetic ISO tests cover discovery, replacement, removal and execution of a loopback configuration. These tests do not boot a Linux kernel.

The tested NixOS image passes `findiso` to its kernel, but its initrd expects a device labeled `nixos-minimal-27.05-x86_64` for `/iso`. The label inside the ISO file is invisible to Linux until the file is attached as a loop device. GRUB's loopback mapping ends at kernel handoff.
