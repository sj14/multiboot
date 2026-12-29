{ pkgs }:
let
  extents = pkgs.pkgsStatic.stdenv.mkDerivation {
    name = "multiboot-extents";
    src = pkgs.exfat.src;
    buildInputs = [ pkgs.pkgsStatic.e2fsprogs ];
    buildPhase = ''
      touch libexfat/config.h
      $CC -static -Os -D_GNU_SOURCE -Ilibexfat ${./exfat.c} libexfat/*.c -o exfat
      $CC -static -Os ${./ext4.c} -lext2fs -lcom_err -o ext4
    '';
    installPhase = "install -Dm755 -t $out/bin exfat ext4";
  };
in
pkgs.runCommand "multiboot-initrds" { nativeBuildInputs = [ pkgs.cpio ]; } ''
  mkdir -p $out common/multiboot ubuntu/scripts/casper-premount nixos/usr/local/lib/systemd/system
  install -m755 -t common/multiboot ${extents}/bin/{ext4,exfat}
  install -m755 ${./setup.sh} common/multiboot/setup
  install -m755 ${./ubuntu.sh} ubuntu/scripts/casper-premount/20iso_scan
  cp ${./multiboot.service} nixos/usr/local/lib/systemd/system/multiboot.service
  for distro in ubuntu nixos; do
    cp -r common/multiboot "$distro/"
    (cd "$distro"
     find . -exec touch -h -d @1 {} +
     find . -mindepth 1 | sort | cpio --quiet --reproducible --owner=0:0 -o -H newc > "$out/$distro.cpio")
  done
''
