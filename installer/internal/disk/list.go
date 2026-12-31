//go:build darwin || windows

package disk

import (
	"fmt"
	"os"
	"text/tabwriter"
)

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
