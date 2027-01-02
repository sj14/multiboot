{ pkgs, installer, portable ? false, initrds ? null }:
pkgs.testers.runNixOSTest {
  name = if portable then "multiboot-portable" else "multiboot-installer";
  nodes.machine = { ... }: {
    environment.systemPackages = [
      (if portable then pkgs.writeShellScriptBin "multiboot" ''
        exec chroot /portable /multiboot-linux-x86_64/multiboot "$@"
      '' else installer)
      pkgs.util-linux
    ];
    boot.kernelModules = [
      "usb_storage"
      "xhci_pci"
      "exfat"
    ];
    virtualisation.qemu.options = [
      "-device qemu-xhci"
      "-drive if=none,id=stick,format=raw,file=/tmp/usb.raw"
      "-device usb-storage,drive=stick,removable=on"
    ];
  };
  testScript = ''
    with open("/tmp/usb.raw", "xb") as disk:
        disk.truncate(1024**3)
    machine.wait_for_unit("multi-user.target")
    machine.succeed("udevadm settle; lsblk")
    ${pkgs.lib.optionalString portable ''
      # Only kernel and device state are provided by the host.
      machine.succeed("mkdir -p /portable/{bin,dev,sys,proc,run,tmp,mnt}")
      machine.succeed("tar -C /portable -xzf ${installer}/multiboot-linux-x86_64.tar.gz")
      for directory in ("dev", "sys", "proc", "run"):
          machine.succeed(f"mount --rbind /{directory} /portable/{directory}")
    ''}
    mountpoint = "${if portable then "/portable/mnt" else "/mnt"}"
    machine.fail("multiboot install /dev/vda")
    machine.fail("multiboot update /dev/sda")
    machine.fail("echo NO | script -qec 'multiboot install /dev/sda' /dev/null")
    # A two-partition prototype must never be treated as a BIOS-capable drive.
    machine.succeed("printf 'label: gpt\\nsize=256MiB,type=U\\ntype=L\\n' | sfdisk /dev/sda")
    machine.succeed("udevadm settle; sha256sum /dev/sda > /tmp/old-layout")
    machine.fail("multiboot update /dev/sda")
    machine.succeed("sha256sum -c /tmp/old-layout")
    machine.fail("multiboot install /dev/sda ext4")
    machine.succeed("echo 'ERASE /dev/sda' | script -qec 'multiboot install /dev/sda' /dev/null")
    machine.succeed("test $(blkid -p -s TYPE -o value /dev/sda3) = exfat")
    ${pkgs.lib.optionalString (!portable) ''
      machine.succeed("${pkgs.exfatprogs}/bin/fsck.exfat -n /dev/sda3")
      machine.succeed("${pkgs.dosfstools}/bin/fsck.fat -n /dev/sda2")
      machine.succeed("${pkgs.mtools}/bin/mdir -i /dev/sda2 ::EFI/BOOT/BOOTX64.EFI ::EFI/BOOT/BOOTIA32.EFI ::EFI/BOOT/BOOTAA64.EFI ::BIOS.TAR")
      # The GUI passes the selected insertion's diskseq through pkexec.
      seq = machine.succeed("cat /sys/class/block/sda/diskseq").strip()
      machine.succeed("env -i HOME=/proc/no-cache ${installer}/bin/multiboot | grep Usage")
      machine.succeed("env -i HOME=/proc/no-cache ${installer}/bin/multiboot list | grep /dev/sda")
      machine.fail(f"multiboot internal-apply install /dev/sda {seq} 'ERASE /dev/sdb'")
      machine.fail(f"multiboot internal-apply install /dev/sda {int(seq)+1} 'ERASE /dev/sda'")
      machine.fail(f'multiboot internal-apply update /dev/sda {int(seq)+1} ""')
      machine.succeed(f'multiboot internal-apply update /dev/sda {seq} ""')
    ''}
    machine.succeed(f"mkdir -p {mountpoint} && mount /dev/sda3 {mountpoint} && test -d {mountpoint}/efi && echo sample >{mountpoint}/isos/example.iso")
    machine.fail("multiboot install /dev/sda")
    machine.fail("multiboot update /dev/sda")
    machine.succeed(f"umount {mountpoint}; sha256sum /dev/sda3 > /tmp/before")
    machine.succeed("dd if=/dev/sda of=/tmp/mbr bs=512 count=1; sha256sum /dev/sda1 > /tmp/bios")
    machine.succeed("dd if=/dev/zero of=/dev/sda1 bs=512 count=1; dd if=/dev/zero of=/dev/sda bs=440 count=1")
    machine.succeed("multiboot update /dev/sda")
    machine.succeed("cmp -n 512 /tmp/mbr /dev/sda && sha256sum -c /tmp/bios")
    machine.succeed("sfdisk --verify /dev/sda")
    ${pkgs.lib.optionalString (!portable) ''
      # Save the updated stick before the destructive legacy filesystem test.
      import gzip
      import shutil

      machine.succeed("sha256sum -c /tmp/before && blockdev --flushbufs /dev/sda")
      with open("/tmp/usb.raw", "rb") as source_disk, gzip.open(machine.out_dir / "usb.img.gz", "wb", compresslevel=1) as snapshot:
          shutil.copyfileobj(source_disk, snapshot, length=1024**2)
    ''}
    machine.succeed("sha256sum -c /tmp/before")
    # Reject legacy filesystems before writing either boot loader.
    machine.succeed("${pkgs.e2fsprogs}/bin/mkfs.ext4 -F -L MBDATA /dev/sda3")
    machine.succeed("sha256sum /dev/sda > /tmp/legacy")
    machine.fail("multiboot update /dev/sda")
    machine.succeed("sha256sum -c /tmp/legacy")
    ${pkgs.lib.optionalString (!portable) ''
      # Check that updates preserve unrelated files on the ESP.
      machine.succeed("echo 'ERASE /dev/sda' | script -qec 'multiboot install /dev/sda' /dev/null")
      machine.succeed("${pkgs.mtools}/bin/mcopy -i /dev/sda2 /etc/hostname ::KEEP.TXT")
      # Simulate a drive prepared before ARM64 support.
      machine.succeed("${pkgs.mtools}/bin/mdel -i /dev/sda2 ::EFI/BOOT/BOOTIA32.EFI ::EFI/BOOT/BOOTAA64.EFI")
      machine.succeed("sha256sum /dev/sda3 > /tmp/reference-data")
      machine.succeed("PATH=/empty ${installer}/bin/multiboot update /dev/sda")
      machine.succeed("sha256sum -c /tmp/reference-data")
      machine.succeed("${pkgs.mtools}/bin/mdir -i /dev/sda2 ::EFI/BOOT/BOOTIA32.EFI ::EFI/BOOT/BOOTAA64.EFI")
      machine.succeed("${pkgs.mtools}/bin/mtype -i /dev/sda2 ::KEEP.TXT | cmp - /etc/hostname")
      machine.succeed("${pkgs.dosfstools}/bin/fsck.fat -n /dev/sda2")
    ''}
    ${pkgs.lib.optionalString (initrds != null) ''
      # Exercise the actual initramfs binary without another VM.
      machine.succeed("cd / && ${pkgs.cpio}/bin/cpio -id < ${initrds}/multiboot.cpio")
      machine.succeed("modprobe dm_mod")
      machine.succeed("dd if=/dev/urandom of=/tmp/source bs=512 count=32")
      source = machine.succeed("losetup --find --show /tmp/source").strip()
      mapper = f"/multiboot/mapper {source}"
      for invalid in ("", "0 0", "0 3", "31 4", "-1 4", "0 4 extra", "18446744073709551616 4"):
          machine.fail(f"echo '{invalid}' | {mapper}")
      machine.succeed("test ! -e /dev/mapper/multiboot")
      machine.succeed(f"test $(blockdev --getro {source}) = 0")
      # A conflicting path forces verification to fail after activation.
      # The following create only works if the helper removed its device.
      machine.succeed("mkdir /dev/mapper/multiboot")
      machine.fail(f"echo '4 8' | {mapper}")
      machine.succeed("udevadm settle")
      machine.succeed("rmdir /dev/mapper/multiboot")
      machine.succeed(f"printf '16 4\\n0 4\\n' | {mapper}")
      machine.succeed(f"test $(blockdev --getro {source}) = 1")
      machine.succeed("test $(blockdev --getro /dev/mapper/multiboot) = 1")
      # An existing mapping must survive a failed second create.
      machine.fail(f"echo '4 8' | {mapper}")
      machine.succeed("dd if=/tmp/source bs=512 skip=16 count=4 >/tmp/expected")
      machine.succeed("dd if=/tmp/source bs=512 count=4 >>/tmp/expected")
      machine.succeed("cmp /tmp/expected /dev/mapper/multiboot")
    ''}
  '';
}
