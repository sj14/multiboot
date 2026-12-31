package disk

import (
	"encoding/xml"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"regexp"
	"strconv"
	"strings"
	"text/tabwriter"
)

var diskPath = regexp.MustCompile(`^/dev/disk[0-9]+$`)

// ioreg emits XML plists. Dictionaries alternate keys and values. Read only
// the typed properties we need; unrelated entries can include binary data.
type property struct {
	XMLName xml.Name
	Text    string     `xml:",chardata"`
	Items   []property `xml:",any"`
}

func (p property) get(key string) property {
	if p.XMLName.Local == "dict" {
		for i := 0; i+1 < len(p.Items); i += 2 {
			if p.Items[i].XMLName.Local == "key" && p.Items[i].Text == key {
				return p.Items[i+1]
			}
		}
	}
	return property{}
}

func (p property) number(key string) int64 {
	v := p.get(key)
	if v.XMLName.Local == "integer" {
		if n, err := strconv.ParseInt(v.Text, 10, 64); err == nil {
			return n
		}
	}
	return -1
}

func (p property) children() []property {
	return p.get("IORegistryEntryChildren").Items
}

type medium struct {
	Drive
	minor int64
	parts map[string]Extent
	open  bool
}

func scan() ([]medium, error) {
	// Device -> storage driver -> whole media -> scheme -> partitions.
	out, err := exec.Command("/usr/sbin/ioreg", "-a", "-l", "-r", "-c", "IOBlockStorageDevice", "-d", "5").Output()
	if err != nil {
		return nil, fmt.Errorf("reading I/O Registry: %w", err)
	}
	return parseMedia(out)
}

func parseMedia(data []byte) ([]medium, error) {
	var plist struct {
		Array property `xml:"array"`
	}
	if err := xml.Unmarshal(data, &plist); err != nil {
		return nil, err
	}
	if plist.Array.XMLName.Local != "array" {
		return nil, errors.New("invalid I/O Registry response")
	}
	var result []medium
	for _, dev := range plist.Array.Items {
		protocol := dev.get("Protocol Characteristics")
		if protocol.get("Physical Interconnect").Text != "USB" || protocol.get("Physical Interconnect Location").Text != "External" {
			continue
		}
		info := dev.get("Device Characteristics")
		for _, driver := range dev.children() {
			for _, m := range driver.children() {
				path := "/dev/" + m.get("BSD Name").Text
				if !diskPath.MatchString(path) || m.get("Whole").XMLName.Local != "true" || m.get("Removable").XMLName.Local != "true" {
					continue
				}
				result = append(result, describe(path, info, m))
			}
		}
	}
	return result, nil
}

func describe(path string, info, m property) medium {
	d := medium{minor: m.number("BSD Minor"), parts: make(map[string]Extent)}
	d.Path = path
	d.Model = strings.TrimSpace(info.get("Product Name").Text)
	d.Serial = strings.TrimSpace(info.get("Serial Number").Text)
	d.Bytes = uint64(max(0, m.number("Size")))
	id := m.number("IORegistryEntryID")
	state := m.get("Open").XMLName.Local
	d.open = state == "true"
	switch {
	case id <= 0 || d.minor < 0 || (!d.open && state != "false"):
		d.Unavailable = "Cannot identify drive reliably."
	case m.get("Writable").XMLName.Local != "true":
		d.Unavailable = "Drive is read-only."
	case m.number("Preferred Block Size") != SectorSize || d.Bytes%SectorSize != 0:
		d.Unavailable = "Expected 512-byte logical sectors."
	case d.Bytes < 1<<30:
		d.Unavailable = "Minimum size: 1 GiB."
	default:
		d.Sequence = strconv.FormatInt(id, 10)
		if d.open {
			d.Unavailable = "In use. Run diskutil unmountDisk " + path + " and refresh."
		}
	}
	for _, scheme := range m.children() {
		for _, part := range scheme.children() {
			name := part.get("BSD Name").Text
			if name != "" {
				d.parts["/dev/"+name] = Extent{part.number("Base"), part.number("Size")}
			}
		}
	}
	return d
}

func Drives() ([]Drive, error) {
	media, err := scan()
	if err != nil {
		return nil, err
	}
	drives := make([]Drive, len(media))
	for i, m := range media {
		drives[i] = m.Drive
	}
	return drives, nil
}

func List() error {
	drives, err := Drives()
	if err != nil {
		return err
	}
	w := tabwriter.NewWriter(os.Stdout, 0, 0, 2, ' ', 0)
	fmt.Fprintln(w, "PATH\tGiB\tMODEL\tSERIAL\tSTATUS")
	for _, d := range drives {
		fmt.Fprintf(w, "%s\t%.2f\t%q\t%q\t%s\n", d.Path, float64(d.Bytes)/(1<<30), d.Model, d.Serial, d.Unavailable)
	}
	return w.Flush()
}
