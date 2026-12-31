{ pkgs, installers, linuxGUI, bootAssets }:
let
  sources = pkgs.runCommand "installer-sources" { } ''
    mkdir -p "$out/licenses"
    cp -r ${installers.installer-linux-amd64-cli.goModules} "$out/sources"
    cd "$out/sources"
    find . -type f \( -iname 'license*' -o -iname 'copying*' -o -iname 'notice*' \
      -o -iname 'copyright*' \) -exec install -Dm644 {} "$out/licenses/{}" \;
    tar -xOf ${pkgs.go.src} go/LICENSE > "$out/licenses/Go-LICENSE"
  '';
  archive = platform: installer:
    let
      name = "multiboot-${platform}";
      windows = pkgs.lib.hasPrefix "windows-" platform;
      exe = "multiboot" + pkgs.lib.optionalString windows ".exe";
    in
    pkgs.runCommand name {
      nativeBuildInputs = [ pkgs.python3 pkgs.zip ];
    } ''
      mkdir -p "$out" ${name}
      cd ${name}
      cp ${installer}/bin/${exe} .
      python3 - <<'PY'
      from pathlib import Path

      binary = Path("${exe}").read_bytes()
      for asset in Path("${bootAssets}").iterdir():
          if asset.read_bytes() not in binary:
              raise SystemExit(f"Missing embedded boot file: {asset.name}")
      PY
      cp ${../README.md} README.md
      cp ${../LICENSE} LICENSE
      cp -r ${sources}/licenses .
      cd ..
      ${if windows then ''
        find ${name} -print | sort | zip -X -q "$out/${name}.zip" -@
      '' else ''
        tar --sort=name --mtime=@1 --owner=0 --group=0 -czf "$out/${name}.tar.gz" ${name}
      ''}
    '';
  package = archive "linux-x86_64" installers.installer-linux-amd64-cli;
in {
  inherit sources package;
  release = pkgs.symlinkJoin {
    name = "multiboot-release-installers";
    paths = [
      package
      (archive "linux-arm64" installers.installer-linux-arm64-cli)
      (archive "linux-x86_64-gui" linuxGUI)
      (archive "linux-arm64-gui" installers.installer-linux-arm64)
      (archive "macos-x86_64" installers.installer-darwin-amd64)
      (archive "macos-arm64" installers.installer-darwin-arm64)
      (archive "windows-x86_64" installers.installer-windows-amd64)
    ];
  };
}
