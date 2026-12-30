package installer

import "testing"

func TestUsage(t *testing.T) {
	mounts := `32 20 8:3 / /mnt rw shared:1 - exfat /dev/disk/by-label/MBDATA rw
33 20 0:42 / /home rw - btrfs /dev/sdb1 rw`
	swaps := "Filename Type Size Used Priority\n/dev/sdc2 partition 1024 0 -1\n"
	used, err := parseUsage(mounts, swaps)
	if err != nil {
		t.Fatal(err)
	}
	for key, want := range map[string]string{"8:3": "/mnt", "/dev/sdb1": "/home", "/dev/sdc2": "[SWAP]"} {
		if used[key] != want {
			t.Errorf("%s: got %q, want %q", key, used[key], want)
		}
	}
	if _, err := parseUsage("invalid", swaps); err == nil {
		t.Fatal("accepted malformed mountinfo")
	}
}
