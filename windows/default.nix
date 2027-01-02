{ pkgs }:
pkgs.pkgsCross.mingw-msvcrt-x86_64.stdenv.mkDerivation {
  name = "disktrove-winpe";
  dontUnpack = true;
  buildPhase = ''
    $CC -Os -Wall -Wextra -Wl,--no-insert-timestamp ${./setup.c} -o dtsetup.exe -lvirtdisk -lole32
  '';
  installPhase = ''
    mkdir -p $out
    cp dtsetup.exe $out/
    printf '%s\r\n' '[LaunchApps]' '%SYSTEMROOT%\System32\wpeinit.exe' '%SYSTEMROOT%\System32\dtsetup.exe' > $out/winpeshl.ini
  '';
}
