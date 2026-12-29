{ pkgs, installer }:
pkgs.testers.runNixOSTest {
  name = "multiboot-installer";
  nodes.machine = { ... }: {
    environment.systemPackages = [
      installer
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
    machine.fail("multiboot install /dev/vda")
    machine.fail("multiboot update /dev/sda")
    machine.fail("echo NO | script -qec 'multiboot install /dev/sda' /dev/null")
    for filesystem in ("ext4", "exfat"):
        option = "" if filesystem == "ext4" else " exfat"
        machine.succeed(f"echo 'ERASE /dev/sda' | script -qec 'multiboot install /dev/sda{option}' /dev/null")
        machine.succeed(f"test $(blkid -s TYPE -o value /dev/sda2) = {filesystem}")
        machine.succeed("mkdir -p /mnt && mount /dev/sda2 /mnt && echo sample >/mnt/isos/example.iso")
        machine.fail("multiboot install /dev/sda")
        machine.fail("multiboot update /dev/sda")
        machine.succeed("umount /mnt; sha256sum /dev/sda2 > /tmp/before")
        machine.succeed("multiboot update /dev/sda")
        machine.succeed("sha256sum -c /tmp/before")
  '';
}
