{ pkgs, static ? pkgs.pkgsStatic }:
let
  dmsetup = static.lvm2.overrideAttrs {
    postBuild = ''
      make -C libdm/dm-tools dmsetup.static
    '';
    installPhase = ''
      install -Dm755 libdm/dm-tools/dmsetup.static $out/bin/dmsetup
    '';
  };
  init = static.stdenv.mkDerivation {
    name = "multiboot-init";
    dontUnpack = true;
    buildPhase = ''
      $CC -static -Os ${./init.c} -o init
    '';
    installPhase = "install -Dm755 init $out/bin/init";
  };
in
pkgs.runCommand "multiboot-initrds" { nativeBuildInputs = [ pkgs.cpio ]; } ''
  mkdir -p $out multiboot/bin
  install -m755 -t multiboot/bin ${static.busybox}/bin/busybox \
    ${static.util-linuxMinimal.bin}/bin/{blkid,blockdev} ${dmsetup}/bin/dmsetup
  for applet in sh mkdir readlink rm sleep stat tr tar unxz insmod uname; do
    ln -s busybox multiboot/bin/$applet
  done
  install -m755 -t multiboot ${init}/bin/init
  install -m755 ${./mapper.sh} multiboot/mapper
  install -m644 ${./debian.sh} multiboot/debian.sh
  install -m755 ${./setup.sh} multiboot/setup
  find multiboot -exec touch -h -d @1 {} +
  mkdir -p conf/conf.d
  cp ${./probe} multiboot/probe
  cp ${./register} conf/conf.d/multiboot
  mkdir -p etc/udev/rules.d
  cp ${./rules} etc/udev/rules.d/91-multiboot.rules
  install -m755 ${./partition} multiboot/partition
  find ./multiboot conf etc | sort | cpio --quiet --reproducible --owner=0:0 -o -H newc > $out/multiboot.cpio
''
