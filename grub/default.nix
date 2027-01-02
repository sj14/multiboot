{ pkgs, package ? pkgs.grub2_efi }:
package.overrideAttrs (old: {
  postPatch = old.postPatch + ''
    cp ${pkgs.runCommand "freebsd-root.h" { nativeBuildInputs = [ pkgs.python3 pkgs.xorriso ]; } ''
      python3 ${./freebsd}/template.py > $out
    ''} grub-core/commands/freebsd-root.h
    patch -p1 < ${./extents.patch}
    cp ${./mbconfig.c} grub-core/commands/mbconfig.c
    cp ${./mbmap.c} grub-core/commands/mbmap.c
    cp ${./mbmap.h} grub-core/commands/mbmap.h
    cp ${./mbdvd.c} grub-core/commands/mbdvd.c
    cp ${./mbwindows.c} grub-core/commands/mbwindows.c
    cat >> grub-core/Makefile.core.def <<'MODULE'
    module = {
      name = mbconfig;
      common = commands/mbconfig.c;
      common = commands/mbmap.c;
      x86_64_efi = commands/mbdvd.c;
      enable = x86_64_efi;
      enable = i386_efi;
      enable = arm64_efi;
      enable = i386_pc;
    };
    module = {
      name = mbwindows;
      common = commands/mbwindows.c;
      enable = x86_64_efi;
    };
    MODULE
  '';
})
