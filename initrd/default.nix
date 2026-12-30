{ pkgs }:
let
  extents = pkgs.pkgsStatic.stdenv.mkDerivation {
    name = "multiboot-extents";
    src = pkgs.exfat.src;
    buildInputs = [ pkgs.pkgsStatic.e2fsprogs ];
    buildPhase = ''
      touch libexfat/config.h
      $CC -static -Os ${./init.c} -o init
      $CC -static -Os -D_GNU_SOURCE -Ilibexfat ${./exfat.c} libexfat/*.c -o exfat
      $CC -static -Os ${./ext4.c} -lext2fs -lcom_err -o ext4
    '';
    installPhase = "install -Dm755 -t $out/bin exfat ext4 init";
  };
in
pkgs.runCommand "multiboot-initrds" { nativeBuildInputs = [ pkgs.cpio ]; } ''
  mkdir -p $out multiboot
  install -m755 -t multiboot ${extents}/bin/{ext4,exfat,init}
  install -m755 -t multiboot ${pkgs.pkgsStatic.util-linuxMinimal.bin}/bin/losetup
  install -m755 ${./setup.sh} multiboot/setup
  find multiboot -exec touch -h -d @1 {} +
  find ./multiboot | sort | cpio --quiet --reproducible --owner=0:0 -o -H newc > $out/multiboot.cpio
''
