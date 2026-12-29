#!/bin/sh
set -eu
unset CDPATH
name=${0##*/}
if [ "$name" = multiboot ]; then
    root=$(cd -P -- "${0%/*}" && pwd)
    case "$root" in
        *:*|*';'*) echo "Extract to a directory without ':' or ';'." >&2; exit 1 ;;
    esac
    export PATH="$root/bin" LC_ALL=C EFI="$root/BOOTX64.EFI"
    export BIOS="$root/bios"
    export MKE2FS_CONFIG="$root/mke2fs.conf"
    export GCONV_PATH="$root/lib/gconv"
    name=bash
    set -- -euo pipefail "$root/installer.sh" "$@"
else
    root=${0%/bin/*}
fi

# Preserve the command name for multicall binaries (coreutils and mtools).
exec "$root/lib/ld-linux-x86-64.so.2" --library-path "$root/lib" \
    --argv0 "$name" "$root/libexec/$name" "$@"
