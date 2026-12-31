{ pkgs, installer, bootAssets }:
let
  sources = pkgs.runCommand "installer-sources" { } ''
    mkdir -p "$out/licenses"
    cp -r ${installer.goModules} "$out/sources"
    cd "$out/sources"
    find . -type f \( -iname 'license*' -o -iname 'copying*' -o -iname 'notice*' \
      -o -iname 'copyright*' \) -exec install -Dm644 {} "$out/licenses/{}" \;
    tar -xOf ${pkgs.go.src} go/LICENSE > "$out/licenses/Go-LICENSE"
  '';
in {
  inherit sources;
  package = pkgs.runCommand "multiboot-linux-x86_64" {
    nativeBuildInputs = [ pkgs.python3 ];
  } ''
    mkdir -p "$out" multiboot-linux-x86_64
    cd multiboot-linux-x86_64
    cp ${installer}/bin/multiboot .
    python3 - <<'PY'
    from pathlib import Path

    binary = Path("multiboot").read_bytes()
    for asset in Path("${bootAssets}").iterdir():
        if asset.read_bytes() not in binary:
            raise SystemExit(f"Missing embedded boot file: {asset.name}")
    PY
    cp ${../README.md} README.md
    cp ${../LICENSE} LICENSE
    cp -r ${sources}/licenses .
    cd ..
    tar --sort=name --mtime=@1 --owner=0 --group=0 -czf \
      "$out/multiboot-linux-x86_64.tar.gz" multiboot-linux-x86_64
  '';
}
