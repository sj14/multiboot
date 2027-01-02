{ pkgs, package ? pkgs.grub2_efi }:
package.overrideAttrs (old: {
  postPatch = old.postPatch + ''
    cp ${pkgs.runCommand "freebsd-root.h" { nativeBuildInputs = [ pkgs.python3 pkgs.xorriso ]; } ''
      python3 ${./freebsd}/template.py > $out
    ''} grub-core/commands/freebsd-root.h
    patch -p1 < ${./extents.patch}
    cp ${./dtconfig.c} grub-core/commands/dtconfig.c
    cp ${./dtmap.c} grub-core/commands/dtmap.c
    cp ${./dtmap.h} grub-core/commands/dtmap.h
    cp ${./dtdvd.c} grub-core/commands/dtdvd.c
    cp ${./dtwindows.c} grub-core/commands/dtwindows.c
    cat >> grub-core/Makefile.core.def <<'MODULE'
    module = {
      name = dtconfig;
      common = commands/dtconfig.c;
      common = commands/dtmap.c;
      x86_64_efi = commands/dtdvd.c;
      enable = x86_64_efi;
      enable = i386_efi;
      enable = arm64_efi;
      enable = i386_pc;
    };
    module = {
      name = dtwindows;
      common = commands/dtwindows.c;
      enable = x86_64_efi;
    };
    MODULE
  '';
})
