#!/usr/bin/env bash
# Refresh the installer vendorHash after updating Go dependencies.
set -euo pipefail

cd "$(git rev-parse --show-toplevel)"

# A fixed-output derivation can reuse the old hash from the Nix store.
# Vendor into a fresh directory to always hash the current dependencies.
tmp=$(mktemp -d)
trap 'rm -rf -- "$tmp/vendor"; rmdir "$tmp"' EXIT
go -C installer mod vendor -o "$tmp/vendor"
new_hash=$(nix hash path "$tmp/vendor")
old_hash=$(sed -n 's/^ *vendorHash = "\(sha256-[^"]*\)";$/\1/p' flake.nix)

if [[ ! $old_hash =~ ^sha256-[A-Za-z0-9+/]{43}=$ ]]; then
	echo "Expected one vendorHash in flake.nix." >&2
	exit 1
fi
if [[ $old_hash == "$new_hash" ]]; then
	echo "vendorHash is up to date."
	exit 0
fi

sed -i "s|vendorHash = \"$old_hash\"|vendorHash = \"$new_hash\"|" flake.nix
echo "vendorHash updated: $old_hash -> $new_hash"
