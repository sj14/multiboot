{ pkgs }:
let
  init = pkgs.pkgsStatic.stdenv.mkDerivation {
    name = "multiboot-init";
    dontUnpack = true;
    buildPhase = "$CC -static -Os ${./init.c} -o init";
    installPhase = "install -Dm755 init $out/bin/init";
  };
in
pkgs.runCommand "multiboot-initrds" { nativeBuildInputs = [ pkgs.cpio ]; } ''
  mkdir -p $out multiboot
  install -m755 -t multiboot ${init}/bin/init
  install -m644 ${./debian.sh} multiboot/debian.sh
  install -m755 ${./setup.sh} multiboot/setup
  find multiboot -exec touch -h -d @1 {} +
  find ./multiboot | sort | cpio --quiet --reproducible --owner=0:0 -o -H newc > $out/multiboot.cpio
''
