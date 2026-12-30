{ pkgs, initrds }:
let
  grub = import ./. { inherit pkgs; package = pkgs.grub2; };
in pkgs.runCommand "multiboot-bios" { nativeBuildInputs = [ grub pkgs.python3 ]; } ''
  mkdir -p "$out" files/boot/grub/{i386-pc,fonts}
  modules=${grub}/lib/grub/i386-pc
  cp "$modules"/*.mod "$modules"/*.lst files/boot/grub/i386-pc/
  cp ${grub}/share/grub/unicode.pf2 files/boot/grub/fonts/
  cp ${../grub.cfg} files/boot/grub/grub.cfg
  cp ${./linux.cfg} files/linux.cfg
  cp ${./debian.cfg} files/debian.cfg
  cp ${initrds}/multiboot.cpio files/
  tar --format=ustar --sort=name --mtime=@1 --owner=0 --group=0 \
    -cf "$out/BIOS.TAR" -C files boot linux.cfg debian.cfg multiboot.cpio
  grub-mkimage -O i386-pc -p '(,gpt2)/' -c ${./bios.cfg} -o core.img \
    biosdisk part_gpt fat normal loopback tar regexp serial probe \
    exfat iso9660 udf linux mbconfig configfile sleep
  python3 ${./embed.py} "$modules/boot.img" core.img "$out"
''
