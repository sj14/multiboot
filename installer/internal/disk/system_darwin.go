package disk

import (
	"encoding/xml"
	"errors"
	"fmt"
	"os/exec"
	"strings"
)

func diskInfo(args ...string) (property, error) {
	out, err := exec.Command("/usr/sbin/diskutil", args...).Output()
	if err != nil {
		return property{}, fmt.Errorf("diskutil %v: %w", args, err)
	}
	var result struct {
		Dict property `xml:"dict"`
	}
	if err := xml.Unmarshal(out, &result); err != nil {
		return property{}, err
	}
	return result.Dict, nil
}

var errSystemDisk = errors.New("refusing the macOS system disk")

func checkSystemDisk(path string) error {
	root, err := diskInfo("info", "-plist", "/")
	if err != nil {
		return err
	}
	parent := root.get("ParentWholeDisk").Text
	if !diskPath.MatchString("/dev/" + parent) {
		return errors.New("cannot identify the macOS system disk")
	}
	if path == "/dev/"+parent {
		return errSystemDisk
	}
	// On APFS the parent is a synthesized container. Reject all physical
	// stores, including both members of a Fusion Drive.
	if root.get("FilesystemType").Text != "apfs" {
		return errors.New("cannot verify a non-APFS system disk")
	}
	list, err := diskInfo("apfs", "list", "-plist")
	if err != nil {
		return err
	}
	for _, container := range list.get("Containers").Items {
		if container.get("ContainerReference").Text != parent {
			continue
		}
		stores := container.get("PhysicalStores").Items
		if len(stores) == 0 {
			break
		}
		for _, store := range stores {
			name := store.get("DeviceIdentifier").Text
			if name == "" {
				return errors.New("missing APFS physical store")
			}
			if "/dev/"+name == path || strings.HasPrefix("/dev/"+name, path+"s") {
				return errSystemDisk
			}
		}
		return nil
	}
	return errors.New("cannot identify APFS physical stores")
}
