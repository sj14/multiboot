{ pkgs, readInit ? null, static ? pkgs.pkgsStatic }:
let
  dmsetup = static.lvm2.overrideAttrs {
    postBuild = ''
      make -C libdm/dm-tools dmsetup.static
    '';
    installPhase = ''
      install -Dm755 libdm/dm-tools/dmsetup.static $out/bin/dmsetup
    '';
  };
in
pkgs.runCommand "disktrove-initrds" { nativeBuildInputs = [ pkgs.cpio ]; } (''
  mkdir -p $out disktrove/bin
  install -m755 -t disktrove/bin ${static.busybox}/bin/busybox \
    ${static.util-linuxMinimal.bin}/bin/{blkid,blockdev} ${dmsetup}/bin/dmsetup
  for applet in sh mkdir rm sleep stat tr tar unxz insmod uname; do
    ln -s busybox disktrove/bin/$applet
  done
  install -m755 ${./early-init} disktrove/init
  install -m755 ${./mapper.sh} disktrove/mapper
  install -m644 ${./debian.sh} disktrove/debian.sh
  find disktrove -exec touch -h -d @1 {} +
  find ./disktrove | sort | cpio --quiet --reproducible --owner=0:0 -o -H newc > $out/disktrove.cpio

'' + pkgs.lib.optionalString (readInit != null) ''
  ln -s /disktrove/init init
  install -m755 ${readInit}/bin/read-init disktrove/read-init
  touch -h -d @1 init disktrove/read-init
  printf '%s\n' init disktrove/read-init | cpio --quiet --reproducible --owner=0:0 -o -H newc > $out/dvd.cpio
'')
