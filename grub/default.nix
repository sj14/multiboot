{ pkgs }:
pkgs.grub2_efi.overrideAttrs (old: {
  postPatch = old.postPatch + ''
    cp ${./mbconfig.c} grub-core/commands/mbconfig.c
    cp ${./mbwindows.c} grub-core/commands/mbwindows.c
    cat >> grub-core/Makefile.core.def <<'MODULE'
    module = {
      name = mbconfig;
      common = commands/mbconfig.c;
      enable = x86_64_efi;
    };
    module = {
      name = mbwindows;
      common = commands/mbwindows.c;
      enable = x86_64_efi;
    };
    MODULE
  '';
})
