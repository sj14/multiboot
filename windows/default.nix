{ pkgs }:
pkgs.pkgsCross.mingw-msvcrt-x86_64.stdenv.mkDerivation {
  name = "multiboot-winpe";
  dontUnpack = true;
  buildPhase = ''
    $CC -Os -Wall -Wextra -Wl,--no-insert-timestamp ${./setup.c} -o mbsetup.exe -lvirtdisk -lole32
  '';
  installPhase = ''
    mkdir -p $out
    cp mbsetup.exe $out/
    printf '%s\r\n' '[LaunchApps]' '%SYSTEMROOT%\System32\wpeinit.exe' '%SYSTEMROOT%\System32\mbsetup.exe' > $out/winpeshl.ini
  '';
}
