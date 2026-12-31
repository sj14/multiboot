package disk

import (
	"errors"
	"strings"
	"testing"
)

func TestSystemDiskRefused(t *testing.T) {
	root, err := diskInfo("info", "-plist", "/")
	if err != nil {
		t.Fatal(err)
	}
	parent := root.get("ParentWholeDisk").Text
	if err := checkSystemDisk("/dev/"+parent); !errors.Is(err, errSystemDisk) {
		t.Fatalf("system container %q: %v", parent, err)
	}
	if err := checkSystemDisk("/dev/disk999999"); err != nil {
		t.Fatal(err)
	}
}

const registry = `<plist><array><dict>
	<key>Protocol Characteristics</key><dict>
		<key>Physical Interconnect</key><string>USB</string>
		<key>Physical Interconnect Location</key><string>External</string>
	</dict>
	<key>Device Characteristics</key><dict>
		<key>Product Name</key><string>Flash &amp; Go</string>
		<key>Serial Number</key><string>1234</string>
	</dict>
	<key>IORegistryEntryChildren</key><array><dict>
	<key>IORegistryEntryChildren</key><array><dict>
		<key>BSD Name</key><string>disk12</string>
		<key>BSD Minor</key><integer>7</integer>
		<key>Whole</key><true/>
		<key>Removable</key><true/>
		<key>Writable</key><true/>
		<key>Open</key><false/>
		<key>IORegistryEntryID</key><integer>4294968453</integer>
		<key>Preferred Block Size</key><integer>512</integer>
		<key>Size</key><integer>4294967296</integer>
		<key>IORegistryEntryChildren</key><array><dict>
		<key>IORegistryEntryChildren</key><array><dict>
			<key>BSD Name</key><string>disk12s1</string>
			<key>Base</key><integer>1048576</integer>
			<key>Size</key><integer>2097152</integer>
		</dict></array></dict></array>
	</dict></array></dict></array>
</dict></array></plist>`

func TestUSBMedia(t *testing.T) {
	media, err := parseMedia([]byte(registry))
	if err != nil {
		t.Fatal(err)
	}
	target := Target{"/dev/disk12", "4294968453"}
	m, err := selectMedium(media, target)
	if err != nil || m.Serial != "1234" || m.Model != "Flash & Go" || m.Bytes != 4<<30 || m.minor != 7 {
		t.Fatalf("unexpected drive: %+v, %v", m, err)
	}
	d := device{medium: m}
	if err := d.CheckPartitions([]Extent{{1048576, 2097152}}); err != nil {
		t.Fatal(err)
	}
	if d.CheckPartitions(nil) == nil || d.CheckPartitions([]Extent{{0, 2097152}}) == nil {
		t.Fatal("accepted incorrect layout")
	}
	target.Sequence = "4294968454"
	if _, err := selectMedium(media, target); err == nil {
		t.Fatal("accepted replacement drive")
	}
}

func TestUnsafeMedia(t *testing.T) {
	for old, replacement := range map[string]string{
		"External": "Internal", "USB": "Virtual Interface", "disk12": "disk12s1",
		"Whole": "Unknown", "Removable": "Unknown", "Writable": "Unknown",
		"Open": "Unknown", "4294968453": "0", "512": "4096", "4294967296": "1024",
	} {
		media, err := parseMedia([]byte(strings.Replace(registry, old, replacement, 1)))
		if err != nil {
			t.Fatal(err)
		}
		if len(media) != 0 && (media[0].Sequence != "" || media[0].Unavailable == "") {
			t.Errorf("accepted unsafe media after replacing %s", old)
		}
	}
}

func TestMountedMediaCanBeSelected(t *testing.T) {
	media, err := parseMedia([]byte(strings.Replace(registry, "<false/>", "<true/>", 1)))
	if err != nil || len(media) != 1 || !media[0].open {
		t.Fatalf("missing mounted drive: %+v, %v", media, err)
	}
	target := media[0].Target
	if _, err := selectMedium(media, target); err != nil {
		t.Fatal(err)
	}
}
