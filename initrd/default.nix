{ pkgs }:
let
  extents = pkgs.pkgsStatic.stdenv.mkDerivation {
    name = "multiboot-extents";
    src = pkgs.exfat.src;
    buildPhase = ''
      touch libexfat/config.h
      $CC -static -Os ${./init.c} -o init
      $CC -static -Os -D_GNU_SOURCE -Ilibexfat ${./exfat.c} libexfat/*.c -o exfat
    '';
    installPhase = "install -Dm755 -t $out/bin exfat init";
  };
in
pkgs.runCommand "multiboot-initrds" { nativeBuildInputs = [ pkgs.cpio ]; } ''
  mkdir -p $out multiboot
  install -m755 -t multiboot ${extents}/bin/{exfat,init}
  install -m644 ${./debian.sh} multiboot/debian.sh
  install -m755 ${./setup.sh} multiboot/setup
  find multiboot -exec touch -h -d @1 {} +
  find ./multiboot | sort | cpio --quiet --reproducible --owner=0:0 -o -H newc > $out/multiboot.cpio
''
