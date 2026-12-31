//go:build imagetest

package disk

import (
	"encoding/xml"
	"errors"
	"fmt"
	"os/exec"
	"path/filepath"
)

// Only the integration test can select an image. Bind the BSD device to
// the backing file reported by hdiutil on every identity check.
func OpenTestImage(path, image string, confirm func(string) error) (Device, error) {
	scanImage := func() ([]medium, error) {
		out, err := exec.Command("/usr/bin/hdiutil", "info", "-plist").Output()
		if err != nil {
			return nil, err
		}
		var info struct {
			Dict property `xml:"dict"`
		}
		if err := xml.Unmarshal(out, &info); err != nil {
			return nil, err
		}
		for _, attached := range info.Dict.get("images").Items {
			name, err := filepath.EvalSymlinks(attached.get("image-path").Text)
			if err != nil || name != image {
				continue
			}
			for _, entry := range attached.get("system-entities").Items {
				if entry.get("dev-entry").Text == path {
					return imageMedia(path)
				}
			}
		}
		return nil, fmt.Errorf("%s is not backed by %s", path, image)
	}
	return openTarget(Target{Path: path}, confirm, scanImage)
}

func imageMedia(path string) ([]medium, error) {
	out, err := exec.Command("/usr/sbin/ioreg", "-a", "-l", "-r", "-c", "IOMedia", "-d", "3").Output()
	if err != nil {
		return nil, err
	}
	var registry struct {
		Array property `xml:"array"`
	}
	if err := xml.Unmarshal(out, &registry); err != nil {
		return nil, err
	}
	for _, m := range registry.Array.Items {
		if "/dev/"+m.get("BSD Name").Text == path && m.get("Whole").XMLName.Local == "true" && m.number("Size") == 1<<30 {
			return []medium{describe(path, property{}, m)}, nil
		}
	}
	return nil, errors.New("expected a whole 1 GiB disk image")
}
