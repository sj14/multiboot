//go:build !bootassets

package installer

// Plain go test and the read-only list command work outside the Nix build.
var espImage, core, mbr, efi, ia32EFI, armEFI, archive []byte
