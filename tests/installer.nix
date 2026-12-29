{ pkgs, installer }:
pkgs.testers.runNixOSTest {
  name = "multiboot-installer";
  nodes.machine = { ... }: {
    environment.systemPackages = [ installer pkgs.util-linux ];
    boot.kernelModules = [ "usb_storage" "xhci_pci" "exfat" ];
    virtualisation.qemu.options = [
      "-device qemu-xhci"
      "-drive if=none,id=stick,format=raw,file=usb.raw"
      "-device usb-storage,drive=stick,removable=on"
    ];
  };
  testScript = ''
    import subprocess
    subprocess.run(["truncate", "-s", "1G", "usb.raw"], check=True)
    machine.wait_for_unit("multi-user.target")
    machine.succeed("udevadm settle; lsblk")
    machine.fail("multiboot install /dev/vda")
    machine.fail("multiboot update /dev/sda")
    machine.succeed("echo 'ERASE /dev/sda' | script -qec 'multiboot install /dev/sda' /dev/null")
    machine.succeed("mount /dev/sda2 /mnt; echo sample >/mnt/isos/example.iso")
    machine.fail("multiboot update /dev/sda")
    machine.succeed("umount /mnt; sha256sum /dev/sda2 > /tmp/before")
    machine.succeed("multiboot update /dev/sda")
    machine.succeed("sha256sum -c /tmp/before")
  '';
}
