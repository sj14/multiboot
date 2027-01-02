//go:build gui

package main

import (
	"errors"
	"fmt"
	"os"
	"sync"

	"github.com/sj14/multiboot/installer/internal/disk"
	"go.hasen.dev/generic"
	ui "go.hasen.dev/shirei"
	"go.hasen.dev/shirei/app"
	w "go.hasen.dev/shirei/widgets"
)

const withGUI = true

type window struct {
	drives                       []disk.Drive
	options                      []w.SelectOption[int]
	selected                     int
	action, confirmation, status string
	busy                         bool
	pending                      sync.WaitGroup
}

func runGUI() error {
	if os.Geteuid() == 0 {
		return errors.New("start Multiboot as a regular user; it requests authorization when needed")
	}
	if !graphicalSession() {
		return errors.New("the GUI requires Wayland or X11")
	}
	var win window
	win.scan()
	generic.AddExitCleanup(win.pending.Wait)
	app.SetupWindow("Multiboot", 540, 352)
	app.Run(win.frame)
	return nil
}

func (win *window) scan() {
	drives, err := disk.Drives()
	win.setDrives(drives)
	if err != nil {
		win.status = err.Error()
	}
}

func (win *window) setDrives(drives []disk.Drive) {
	win.drives = drives
	win.selected = -1
	win.options = nil
	win.status = "Choose a drive to continue."
	if len(drives) == 0 {
		win.status = "Connect a removable USB drive and click Refresh."
	}
	for i, d := range drives {
		label := fmt.Sprintf("%s   %.2f GiB   %s", d.Path, float64(d.Bytes)/(1<<30), d.Model)
		win.options = append(win.options, w.SelectOption[int]{Value: i, Label: label, Icon: w.IcoHardDrive})
	}
}

func (win *window) frame() {
	colors := w.CurrentColorScheme
	canvas := colors.Surfaces.Canvas
	ui.Container(ui.Attrs(ui.Viewport, ui.BackgroundVec(canvas.Background), ui.Pad(24), ui.Gap(16)), func() {
		ui.Container(ui.Attrs(ui.Row, ui.CrossMid, ui.Gap(12)), func() {
			ui.Container(ui.Attrs(ui.Background(217, 76, 48, 1), ui.Corners(10), ui.Pad(10)), func() {
				w.Icon(w.IcoUsb, ui.FontSize(24), ui.TextColor(0, 0, 100, 1))
			})
			ui.Container(ui.Attrs(ui.Gap(3)), func() {
				ui.Label("Multiboot", ui.FontSize(22), ui.FontWeight(ui.WeightBold), ui.TextColorVec(canvas.Text))
				ui.Label("USB installer  ·  x86-64 BIOS + UEFI", ui.FontSize(13), ui.TextColorVec(colors.MutedText))
			})
		})
		if win.busy {
			w.Spinner()
			ui.Label("Preparing the drive. Keep it connected until the operation finishes.", ui.TextColorVec(canvas.Text))
			return
		}
		if win.action != "" {
			win.confirm(win.drives[win.selected])
			return
		}
		win.choose()
	})
}

func (win *window) choose() {
	colors := w.CurrentColorScheme
	panel := colors.Surfaces.Panel
	ui.Container(ui.Attrs(ui.Expand, ui.BackgroundVec(panel.Background), ui.BorderColorVec(panel.Border), ui.BorderWidth(1), ui.Corners(10), ui.Pad(16), ui.Gap(10)), func() {
		ui.Label("USB drive", ui.FontWeight(ui.WeightBold), ui.TextColorVec(panel.Text))
		ui.Container(ui.Attrs(ui.Row, ui.Expand, ui.CrossMid, ui.Gap(10)), func() {
			ui.Container(ui.Attrs(ui.Grow(1)), func() {
				if w.SelectExt(&win.selected, win.options, w.SelectAttrs{Expand: true, Placeholder: "Select a USB drive", Disabled: len(win.drives) == 0}) {
					win.status = "Back up your files before proceeding."
				}
			})
			if w.Button(w.IcoRefreshCw, "Refresh") {
				win.scan()
			}
		})
		serial := "—"
		if win.selected >= 0 && win.drives[win.selected].Serial != "" {
			serial = win.drives[win.selected].Serial
		}
		ui.Label("Serial: "+serial, ui.FontSize(13), ui.TextColorVec(colors.MutedText))
	})
	var drive disk.Drive
	if win.selected >= 0 {
		drive = win.drives[win.selected]
	}
	disabled := drive.Sequence == "" || drive.Unavailable != ""
	ui.Label("Install erases the entire drive and creates a GPT layout with exFAT.\nUpdate replaces the boot files and keeps your files on MBDATA.", ui.TextColorVec(colors.Surfaces.Canvas.Text))
	status := win.status
	if drive.Unavailable != "" {
		status = drive.Unavailable
	}
	ui.Label(status, ui.FontSize(13), ui.TextColorVec(colors.MutedText))
	ui.Container(ui.Attrs(ui.Row, ui.Expand, ui.Gap(10)), func() {
		ui.Container(ui.Attrs(ui.Grow(1)), func() {})
		w.NextButtonAttrs(w.ButtonAttrs{Disabled: disabled})
		if w.Button(w.IcoDownload, "Install…") {
			win.action = "install"
		}
		w.NextButtonAttrs(w.ButtonAttrs{Disabled: disabled, Type: w.ButtonPrimary})
		if w.Button(w.IcoRefreshCw, "Update…") {
			win.action = "update"
		}
	})
}

func (win *window) confirm(d disk.Drive) {
	title, button := "Update boot files?", "Update"
	attrs := w.ButtonAttrs{Type: w.ButtonPrimary}
	if win.action == "install" {
		title, button = "Erase the entire USB drive?", "Erase and install"
		attrs.Type = w.ButtonDestructive
	}
	text := ui.TextColorVec(w.CurrentColorScheme.Surfaces.Canvas.Text)
	ui.Label(title, ui.FontSize(18), ui.FontWeight(ui.WeightBold), text)
	ui.Label(fmt.Sprintf("%s   %.2f GiB   %s\nSerial: %s", d.Path, float64(d.Bytes)/(1<<30), d.Model, d.Serial), text)
	if win.action == "install" {
		ui.Label(fmt.Sprintf(`All partitions and files will be lost. Type "ERASE %s" to confirm.`, d.Path), text)
		w.TextInput(&win.confirmation)
		attrs.Disabled = win.confirmation != "ERASE "+d.Path
	} else {
		ui.Label("Keep the drive connected until the update finishes.", text)
	}
	ui.Container(ui.Attrs(ui.Row, ui.Gap(10)), func() {
		if w.Button(w.IcoX, "Cancel") {
			win.action, win.confirmation = "", ""
			return
		}
		w.NextButtonAttrs(attrs)
		if w.Button(w.IcoCheck, button) {
			win.start(d.Target, win.action, win.confirmation)
		}
	})
}

func (win *window) start(target disk.Target, action, confirmation string) {
	win.action, win.confirmation = "", ""
	win.busy = true
	win.pending.Add(1)
	go func() {
		defer win.pending.Done()
		err := runHelper(target, action, confirmation)
		ui.Post(func() {
			win.busy = false
			win.scan()
			win.status = "Done. Copy trusted ISOs to /isos/ or EFI files to /efi/ on MBDATA."
			if err != nil {
				win.status = err.Error()
			}
		})
	}()
}
