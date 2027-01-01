//go:build bootassets

package installer

import _ "embed"

//go:embed boot/esp.gz
var espImage []byte

//go:embed boot/core.img
var core []byte

//go:embed boot/mbr.bin
var mbr []byte

//go:embed boot/BOOTX64.EFI
var efi []byte

//go:embed boot/BOOTIA32.EFI
var ia32EFI []byte

//go:embed boot/BOOTAA64.EFI
var armEFI []byte

//go:embed boot/BIOS.TAR
var archive []byte
