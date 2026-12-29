{ pkgs, installer, portable ? false }:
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
      # Only /bin/sh and kernel/device state are provided by the host.
      machine.succeed("mkdir -p /portable/{bin,dev,sys,proc,run,tmp,mnt}")
      machine.succeed("cp ${pkgs.pkgsStatic.busybox}/bin/busybox /portable/bin/sh")
      machine.succeed("tar -C /portable -xzf ${installer}/multiboot-linux-x86_64.tar.gz")
      for directory in ("dev", "sys", "proc", "run"):
          machine.succeed(f"mount --rbind /{directory} /portable/{directory}")
    ''}
    mountpoint = "${if portable then "/portable/mnt" else "/mnt"}"
    machine.fail("multiboot install /dev/vda")
    machine.fail("multiboot update /dev/sda")
    machine.fail("echo NO | script -qec 'multiboot install /dev/sda' /dev/null")
    for filesystem in ("exfat", "ext4"):
        option = "" if filesystem == "exfat" else " ext4"
        machine.succeed(f"echo 'ERASE /dev/sda' | script -qec 'multiboot install /dev/sda{option}' /dev/null")
        machine.succeed(f"test $(blkid -s TYPE -o value /dev/sda2) = {filesystem}")
        machine.succeed(f"mkdir -p {mountpoint} && mount /dev/sda2 {mountpoint} && echo sample >{mountpoint}/isos/example.iso")
        machine.fail("multiboot install /dev/sda")
        machine.fail("multiboot update /dev/sda")
        machine.succeed(f"umount {mountpoint}; sha256sum /dev/sda2 > /tmp/before")
        machine.succeed("multiboot update /dev/sda")
        machine.succeed("sha256sum -c /tmp/before")
  '';
}
