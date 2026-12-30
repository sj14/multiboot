{
  description = "UEFI and BIOS multiboot USB for Linux ISOs";
  inputs.nixpkgs.url = "github:NixOS/nixpkgs/nixos-unstable";
  outputs =
    { self, nixpkgs }:
    let
      system = "x86_64-linux";
      pkgs = nixpkgs.legacyPackages.${system};
      windows = import ./windows { inherit pkgs; };
      portable = import ./portable { inherit pkgs efi bios tools; };
      bios = import ./grub/bios.nix { inherit pkgs initrds; };
      grub = import ./grub { inherit pkgs; };
      initrds = import ./initrd { inherit pkgs; };
      efi = pkgs.runCommand "multiboot-efi" { nativeBuildInputs = [ grub ]; } ''
        mkdir -p $out
        export SOURCE_DATE_EPOCH=1700000000
        grub-mkstandalone -O x86_64-efi --locales= --fonts=unicode --themes= \
          --modules='part_gpt fat exfat iso9660 loopback normal regexp linux serial configfile mbconfig udf mbwindows' \
          -o $out/BOOTX64.EFI boot/grub/grub.cfg=${./grub.cfg} \
          windows.cfg=${./grub/windows.cfg} linux.cfg=${./grub/linux.cfg} debian.cfg=${./grub/debian.cfg} \
          multiboot.cpio=${initrds}/multiboot.cpio \
          wimboot.efi=${pkgs.wimboot}/share/wimboot/wimboot.x86_64.efi \
          mbsetup.exe=${windows}/mbsetup.exe winpeshl.ini=${windows}/winpeshl.ini
        cd $out
        sha256sum BOOTX64.EFI > SHA256SUMS
      '';
      tools = with pkgs; [
        coreutils
        diffutils
        systemdMinimal
        util-linux
        gptfdisk
        dosfstools
        exfatprogs
        mtools
      ];
      crossBuild = base: name: args: os: arch:
        let
          exe = name + pkgs.lib.optionalString (os == "windows") ".exe";
        in
        base.overrideAttrs {
          buildPhase = ''
            runHook preBuild
            GOOS=${os} GOARCH=${arch} go build -trimpath -o ${exe} ${args}
            runHook postBuild
          '';
          doCheck = false;
          installPhase = ''
            install -Dm755 ${exe} "$out/bin/${exe}"
          '';
          dontStrip = true;
        };
      crossInstaller = crossBuild self.packages.${system}.installer-linux-amd64 "multiboot" "-tags bootassets ./cmd/multiboot";
      crossGui = os: arch:
        let
          args = pkgs.lib.optionalString (os == "windows") "-ldflags=-H=windowsgui " + ".";
        in
        crossBuild self.packages.${system}.installer-gui "multiboot-gui" args os arch;
    in
    {
      checks.${system} = {
        go-installer = import ./tests/installer.nix {
          inherit pkgs;
          installer = self.packages.${system}.go-installer;
          reference = self.packages.${system}.default;
        };
        installer = import ./tests/installer.nix {
          inherit pkgs initrds;
          installer = self.packages.${system}.default;
        };
        portable = import ./tests/installer.nix {
          inherit pkgs;
          installer = portable.package;
          portable = true;
        };
      };
      packages.${system} = {
        go-installer = self.packages.${system}.installer-linux-amd64;
        installer-windows-amd64 = crossInstaller "windows" "amd64";
        installer-darwin-amd64 = crossInstaller "darwin" "amd64";
        installer-darwin-arm64 = crossInstaller "darwin" "arm64";
        installer-gui-windows-amd64 = crossGui "windows" "amd64";
        installer-gui-darwin-amd64 = crossGui "darwin" "amd64";
        installer-gui-darwin-arm64 = crossGui "darwin" "arm64";
        installer-gui = pkgs.buildGoModule {
          pname = "multiboot-gui";
          version = "dev";
          src = ./installer;
          modRoot = "gui";
          vendorHash = "sha256-bNAI1q4Vw5v9U1ujAztu01+AEmt8I+DWTZ6f8uTRUEI=";
          nativeBuildInputs = [ pkgs.makeWrapper ];
          env.CGO_ENABLED = "0";
          ldflags = [ "-X main.helper=${self.packages.${system}.installer-linux-amd64}/bin/multiboot-helper" ];
          postInstall = ''
            mv "$out/bin/gui" "$out/bin/multiboot-gui"
            wrapProgram "$out/bin/multiboot-gui" \
              --prefix LD_LIBRARY_PATH : ${pkgs.lib.makeLibraryPath (with pkgs; [
                zlib libx11 libxft libxrender fontconfig freetype libxext libxrandr libxscrnsaver
              ])}
          '';
        };
        installer-linux-amd64 = pkgs.buildGoModule {
          pname = "multiboot";
          version = "dev";
          src = pkgs.lib.fileset.toSource {
            root = ./installer;
            fileset = pkgs.lib.fileset.difference ./installer ./installer/gui;
          };
          vendorHash = "sha256-To0qIZ8xEEYExmYojltJDJauYc5Nrhvz2oagR3jVcGk=";
          env.CGO_ENABLED = "0";
          tags = [ "bootassets" ];
          preBuild = ''
            boot=internal/installer/boot
            mkdir -p "$boot"
            cp ${bios}/{core.img,mbr.bin,BIOS.TAR} ${efi}/BOOTX64.EFI "$boot/"
            truncate -s 256M esp.img
            ${pkgs.dosfstools}/bin/mkfs.vfat --invariant -F 32 -n MULTIBOOT esp.img
            export SOURCE_DATE_EPOCH=1700000000
            ${pkgs.mtools}/bin/mmd -i esp.img ::EFI ::EFI/BOOT
            gzip -n -c esp.img > "$boot/esp.gz"
          '';
        };
        inherit efi bios initrds;
        portable = portable.package;
        sources = pkgs.runCommand "multiboot-sources" { } ''
          mkdir -p sources "$out"
          cp -r ${portable.sources}/sources sources/installer
          cp -r ${grub.src} sources/grub
          cp -r ${pkgs.wimboot.src} sources/wimboot
          cp ${pkgs.musl.src} sources/musl.tar.gz
          cp ${pkgs.pkgsStatic.busybox.src} sources/busybox.tar.bz2
          cp ${pkgs.pkgsStatic.lvm2.src} sources/lvm2.tar.gz
          tar --sort=name --mtime=@1 --owner=0 --group=0 -czf "$out/upstream-sources.tar.gz" sources
        '';
        default = pkgs.writeShellApplication {
          name = "multiboot";
          runtimeInputs = tools;
          text = ''
            export EFI=${efi}/BOOTX64.EFI
            export BIOS=${bios}
          ''
          + builtins.readFile ./installer.sh;
        };
      };
      devShells.${system}.default = pkgs.mkShell {
        packages = tools ++ [
          pkgs.go
          pkgs.qemu_kvm
          pkgs.libarchive
          pkgs.python3
          pkgs.xorriso
        ];
        PYTHONPATH = pkgs.fetchurl {
          url = "https://files.pythonhosted.org/packages/21/87/cf1a983e08f6ba817318432ae2a5a76da0e028a632393280899bba661667/fattools-1.1.23-py3-none-any.whl";
          sha256 = "b5622b49db170b00b71abe8ace25783799fe47baa52a307ec8f3d5fdc103354e";
        };
        OVMF = "${pkgs.OVMF.fd}/FV";
        EFI = "${efi}/BOOTX64.EFI";
        BIOS = "${bios}";
      };
    };
}
