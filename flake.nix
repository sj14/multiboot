{
  description = "UEFI and BIOS multiboot USB for Linux ISOs";
  inputs.nixpkgs.url = "github:NixOS/nixpkgs/nixos-unstable";
  outputs =
    { self, nixpkgs }:
    let
      system = "x86_64-linux";
      pkgs = nixpkgs.legacyPackages.${system};
      arm = nixpkgs.legacyPackages.aarch64-linux;
      cross = pkgs.pkgsCross.aarch64-multiplatform;
      grub = import ./grub { inherit pkgs; };
      # GRUB builds native host utilities and freestanding target modules.
      ia32Grub = grub.overrideAttrs (old: {
        grubTarget = "i386-efi";
        configureFlags = builtins.map
          (flag: if flag == "--target=x86_64" then "--target=i386" else flag)
          old.configureFlags;
      });
      armGrub = grub.overrideAttrs (old: let
        cc = cross.stdenv.cc;
        prefix = cc.targetPrefix;
      in {
        grubTarget = "arm64-efi";
        configureFlags = builtins.filter (flag: !pkgs.lib.hasPrefix "--target=" flag) old.configureFlags ++ [
          "--target=aarch64"
          "TARGET_CC=${cc}/bin/${prefix}cc"
          "TARGET_NM=${cc.bintools}/bin/${prefix}nm"
          "TARGET_OBJCOPY=${cc.bintools}/bin/${prefix}objcopy"
          "TARGET_RANLIB=${cc.bintools}/bin/${prefix}ranlib"
          "TARGET_STRIP=${cc.bintools}/bin/${prefix}strip"
        ];
      });
      windows = import ./windows { inherit pkgs; };
      portable = import ./portable {
        inherit pkgs bootAssets;
        installers = self.packages.${system};
        # The Nix-native GUI uses the store loader. Downloads use the host glibc.
        linuxGUI = crossInstaller "linux" "amd64" true;
      };
      biosGrub = import ./grub { inherit pkgs; package = pkgs.grub2; };
      bios = import ./grub/bios.nix { inherit pkgs initrds; grub = biosGrub; };
      initrds = import ./initrd { inherit pkgs; };
      readInit = pkgs.pkgsStatic.stdenv.mkDerivation {
        name = "multiboot-test-read-init";
        dontUnpack = true;
        nativeBuildInputs = [ pkgs.pkg-config ];
        buildInputs = [ pkgs.pkgsStatic.libarchive ];
        buildPhase = ''
          $CC -Os -static -Wall -Wextra ${./tests/read-init.c} -o read-init $(pkg-config --static --libs libarchive)
        '';
        installPhase = "install -Dm755 read-init $out/bin/read-init";
      };
      armInitrds = import ./initrd { inherit pkgs; static = cross.pkgsStatic; };
      efiModules = "part_gpt fat exfat iso9660 loopback normal regexp linux configfile mbconfig udf";
      efiFiles = archive: ''
        boot/grub/grub.cfg=${./grub.cfg} linux.cfg=${./grub/linux.cfg} \
        debian.cfg=${./grub/debian.cfg} multiboot.cpio=${archive}/multiboot.cpio'';
      efi = pkgs.runCommand "multiboot-efi" { nativeBuildInputs = [ grub ]; } ''
        mkdir -p $out
        export SOURCE_DATE_EPOCH=1700000000
        grub-mkstandalone -O x86_64-efi --locales= --fonts=unicode --themes= \
          --modules='${efiModules} serial mbwindows' \
          -o $out/BOOTX64.EFI ${efiFiles initrds} \
          dvd.cpio=${initrds}/dvd.cpio \
          windows.cfg=${./grub/windows.cfg} \
          wimboot.efi=${pkgs.wimboot}/share/wimboot/wimboot.x86_64.efi \
          mbsetup.exe=${windows}/mbsetup.exe winpeshl.ini=${windows}/winpeshl.ini
        grub-mkstandalone -O i386-efi -d ${ia32Grub}/lib/grub/i386-efi \
          --locales= --fonts=unicode --themes= \
          --modules='${efiModules} serial' \
          -o $out/BOOTIA32.EFI ${efiFiles initrds}
        grub-mkstandalone -O arm64-efi -d ${armGrub}/lib/grub/arm64-efi \
          --locales= --fonts=unicode --themes= \
          --modules='${efiModules}' \
          -o $out/BOOTAA64.EFI ${efiFiles armInitrds}
        cd $out
        sha256sum BOOTX64.EFI BOOTIA32.EFI BOOTAA64.EFI > SHA256SUMS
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
      grubTestShell = {
        packages = tools ++ [ pkgs.qemu pkgs.python3 pkgs.xorriso pkgs.cpio pkgs.grub2_efi ];
        ARM_KERNEL = "${arm.linux}/Image";
        ARM_BUSYBOX = "${arm.pkgsStatic.busybox}/bin/busybox";
        ARM_DRIVERS = "${arm.linux.modules}/lib/modules/${arm.linux.modDirVersion}/kernel/drivers";
        AMD64_KERNEL = "${pkgs.linux}/bzImage";
        AMD64_BUSYBOX = "${pkgs.pkgsStatic.busybox}/bin/busybox";
        AMD64_DRIVERS = "${pkgs.linux.modules}/lib/modules/${pkgs.linux.modDirVersion}/kernel/drivers";
        IA32_OVMF = "${pkgs.qemu}/share/qemu";
        PYTHONPATH = pkgs.fetchurl {
          url = "https://files.pythonhosted.org/packages/21/87/cf1a983e08f6ba817318432ae2a5a76da0e028a632393280899bba661667/fattools-1.1.23-py3-none-any.whl";
          sha256 = "b5622b49db170b00b71abe8ace25783799fe47baa52a307ec8f3d5fdc103354e";
        };
        OVMF = "${pkgs.OVMF.fd}/FV";
        AAVMF = "${arm.OVMF.fd}/FV";
      };
      version = self.shortRev or self.dirtyShortRev or "dev";
      installerTags = gui: [ "bootassets" ] ++ pkgs.lib.optional gui "gui";
      bootAssets = pkgs.runCommand "multiboot-boot-assets" {} ''
        mkdir "$out"
        cp ${bios}/{core.img,mbr.bin,BIOS.TAR} ${efi}/{BOOTX64.EFI,BOOTIA32.EFI,BOOTAA64.EFI} "$out/"
        truncate -s 128M esp.img
        ${pkgs.dosfstools}/bin/mkfs.vfat --invariant -F 32 -n MULTIBOOT esp.img
        export SOURCE_DATE_EPOCH=1700000000
        ${pkgs.mtools}/bin/mmd -i esp.img ::EFI ::EFI/BOOT
        gzip -n -c esp.img > "$out/esp.gz"
      '';
      installer = gui: pkgs.buildGoModule {
        pname = "multiboot";
        inherit version;
        src = ./installer;
        vendorHash = "sha256-Tufl9jyzpe4im1NE9PEZghCOxEZVZW1YCehz5Ibp1uk=";
        env.CGO_ENABLED = "0";
        tags = installerTags gui;
        ldflags = [ "-s" "-w" "-X main.version=${version}" ];
        preBuild = ''
          cp -r ${bootAssets} internal/installer/boot
        '';
      };
      crossInstaller = os: arch: gui:
        let
          exe = "multiboot" + pkgs.lib.optionalString (os == "windows") ".exe";
          loader = pkgs.lib.optionalString (os == "linux" && arch == "amd64" && gui)
            "-I /lib64/ld-linux-x86-64.so.2";
          tags = pkgs.lib.concatStringsSep "," (installerTags gui);
        in
        (installer gui).overrideAttrs {
          buildPhase = ''
            runHook preBuild
            GOOS=${os} GOARCH=${arch} go build -trimpath -tags ${tags} \
              -ldflags "-s -w -X main.version=${version} ${loader}" -o ${exe} ./cmd/multiboot
            runHook postBuild
          '';
          doCheck = false;
          installPhase = ''
            install -Dm755 ${exe} "$out/bin/${exe}"
          '';
          dontFixup = true;
        };
    in
    {
      checks.${system} = {
        installer-linux-arm64 = pkgs.runCommand "test-linux-arm64" {
          nativeBuildInputs = [ pkgs.qemu-user ];
        } ''
          qemu-aarch64 -L ${arm.glibc} ${self.packages.${system}.installer-linux-arm64}/bin/multiboot --version
          qemu-aarch64 ${self.packages.${system}.installer-linux-arm64-cli}/bin/multiboot --version
          touch "$out"
        '';
        go-installer = self.checks.${system}.installer;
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
        # Keep final firmware, installers and VM test results out of the CI cache.
        ci-dependencies = pkgs.linkFarm "multiboot-ci-dependencies" {
          inherit grub ia32Grub armGrub biosGrub initrds armInitrds windows;
        };
        go-installer = self.packages.${system}.installer-linux-amd64;
        boot-assets = bootAssets;
        installer-gui = self.packages.${system}.installer-linux-amd64;
        installer-linux-amd64 = installer true;
        installer-linux-amd64-cli = installer false;
        installer-linux-arm64 = crossInstaller "linux" "arm64" true;
        installer-linux-arm64-cli = crossInstaller "linux" "arm64" false;
        installer-windows-amd64 = crossInstaller "windows" "amd64" true;
        installer-darwin-amd64 = crossInstaller "darwin" "amd64" true;
        installer-darwin-arm64 = crossInstaller "darwin" "arm64" true;
        inherit efi bios initrds ia32Grub armGrub armInitrds;
        portable = portable.package;
        release-installers = portable.release;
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
        default = self.packages.${system}.go-installer;
      };
      devShells.${system} = {
        boot = pkgs.mkShell {
          packages = with pkgs; [ qemu python3 coreutils util-linux dosfstools exfatprogs ];
          AAVMF = "${arm.OVMF.fd}/FV";
          IA32_OVMF = "${pkgs.qemu}/share/qemu";
          OVMF = "${pkgs.OVMF.fd}/FV";
        };
        grub-tests = pkgs.mkShell grubTestShell;
        default = pkgs.mkShell (grubTestShell // {
          packages = grubTestShell.packages ++ [ pkgs.go pkgs.libarchive pkgs.squashfsTools ];
          TEST_GRUB = "${grub}";
          TEST_INITRDS = "${initrds}";
          TEST_READ_INIT = "${readInit}/bin/read-init";
          EFI = "${efi}/BOOTX64.EFI";
          BIOS = "${bios}";
        });
      };
    };
}
