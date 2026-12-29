{ pkgs, efi, bios, tools }:
let
  inherit (pkgs) lib;
  bash = pkgs.bashNonInteractive;
  components = with pkgs; [
    bashNonInteractive coreutils diffutils util-linux systemdMinimal exfatprogs
    e2fsprogs dosfstools mtools acl attr bzip2 glibc gmp libarchive libxml2
    ncurses openssl xz zlib zstd
  ];
  sources = pkgs.runCommand "installer-sources" { } ''
    mkdir -p "$out"/{licenses,sources}
    ${lib.concatMapStringsSep "\n" (pkg: ''
      (
        name=${pkg.name}
        mkdir "$name" "$out/licenses/$name"
        cd "$name"
        unpackFile ${pkg.src}
        cp -r */ "$out/sources/$name"
        cd "$out/sources/$name"
        find . -maxdepth 2 -type f \( -iname 'copying*' -o -iname 'licen[cs]e*' \
          -o -iname 'copyright*' -o -iname 'notice*' -o -name README \) \
          -exec cp --parents -t "$out/licenses/$name" {} +
        test -n "$(ls -A "$out/licenses/$name")"
      )
    '') components}
  '';
in {
  inherit sources;
  package = pkgs.runCommand "multiboot-linux-x86_64" {
    nativeBuildInputs = [ pkgs.python3 pkgs.glibc.bin ];
  } ''
    mkdir -p "$out" multiboot-linux-x86_64
    cd multiboot-linux-x86_64
    export PATH=${lib.makeBinPath ([ bash ] ++ tools)}:$PATH
    python3 ${./bundle.py}
    # mtools loads these via iconv at runtime, outside the ELF dependency tree.
    mkdir lib/gconv
    gconv=${pkgs.glibc}/lib/gconv
    cp "$gconv"/{IBM850,UTF-16}.so lib/gconv/
    grep -hE 'IBM850|UTF-16' "$gconv"/gconv-modules{,.d/*.conf} > lib/gconv/gconv-modules
    install -m755 ${./launch.sh} multiboot
    cp ${../installer.sh} installer.sh
    cp ${efi}/BOOTX64.EFI .
    cp -r ${bios} bios
    cp ${pkgs.e2fsprogs.out}/etc/mke2fs.conf .
    cp ${../README.md} README.md
    cp ${../LICENSE} LICENSE
    cp -r ${sources}/licenses .
    cd ..
    tar --sort=name --mtime=@1 --owner=0 --group=0 -czf \
      "$out/multiboot-linux-x86_64.tar.gz" multiboot-linux-x86_64
  '';
}
