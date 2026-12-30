//go:build gui

package main

import (
	"errors"
	"fmt"
	"os"
	"strconv"

	"github.com/sj14/multiboot/installer/internal/disk"
	tk "modernc.org/tk9.0"
	_ "modernc.org/tk9.0/themes/azure"
)

const withGUI = true

type window struct {
	drives                   []disk.Drive
	choice                   *tk.TComboboxWidget
	serial, status           *tk.TLabelWidget
	refresh, install, update *tk.TButtonWidget
	progress                 *tk.TProgressbarWidget
	busy                     bool
}

func runGUI() error {
	if os.Geteuid() == 0 {
		return errors.New("start Multiboot as a regular user; it requests authorization when needed")
	}
	if !graphicalSession() {
		return errors.New("the GUI requires an X11 or XWayland display")
	}
	if err := prepareGUI(); err != nil {
		return err
	}
	tk.Initialize()
	if tk.Error != nil {
		return fmt.Errorf("starting Tk: %w", tk.Error)
	}
	tk.App.WmTitle("Multiboot")
	tk.ActivateTheme("azure light")
	w := newWindow()
	w.scan()
	tk.WmProtocol(tk.App, "WM_DELETE_WINDOW", func() {
		if !w.busy {
			tk.Destroy(tk.App)
		}
	})
	tk.App.Center().Wait()
	return nil
}

func newWindow() *window {
	w := &window{}
	body := tk.TFrame(tk.Padding(24))
	tk.Pack(body, tk.Fill("both"), tk.Expand(true))
	tk.Pack(body.TLabel(tk.Txt("Multiboot"), tk.Font("TkDefaultFont", 20, "bold")), tk.Anchor("w"))
	tk.Pack(body.TLabel(tk.Txt("USB installer  ·  x86-64 BIOS + UEFI")), tk.Anchor("w"))

	tk.Pack(body.TLabel(tk.Txt("USB drive"), tk.Font("TkDefaultFont", 11, "bold")), tk.Anchor("w"), tk.Pady("20 6"))
	row := body.TFrame()
	tk.Pack(row, tk.Fill("x"))
	w.choice = row.TCombobox(tk.Width(42), tk.State("readonly"))
	tk.Bind(w.choice, "<<ComboboxSelected>>", tk.Command(w.selectDrive))
	w.refresh = row.TButton(tk.Txt("Refresh"), tk.Command(w.scan))
	tk.Pack(w.refresh, tk.Side("right"), tk.Padx("10 0"))
	tk.Pack(w.choice, tk.Side("left"), tk.Fill("x"), tk.Expand(true))
	w.serial = body.TLabel(tk.Wraplength(460))
	tk.Pack(w.serial, tk.Anchor("w"), tk.Pady("6 16"))
	tk.Pack(body.TSeparator(), tk.Fill("x"))
	tk.Pack(body.TLabel(tk.Txt("Install erases the entire drive and creates a GPT layout with exFAT.\nUpdate replaces the boot files and keeps your ISOs."), tk.Justify("left")), tk.Anchor("w"), tk.Pady(16))
	w.status = body.TLabel(tk.Wraplength(480), tk.Justify("left"))
	tk.Pack(w.status, tk.Anchor("w"))
	w.progress = body.TProgressbar()
	tk.Pack(w.progress, tk.Fill("x"), tk.Pady("8 18"))
	actions := body.TFrame()
	tk.Pack(actions, tk.Fill("x"))
	w.install = actions.TButton(tk.Txt("Install…"), tk.Command(func() { w.confirm("install") }))
	w.update = actions.TButton(tk.Txt("Update…"), tk.Command(func() { w.confirm("update") }))
	tk.Pack(w.update, tk.Side("right"))
	tk.Pack(w.install, tk.Side("right"), tk.Padx("0 10"))
	return w
}

func (w *window) scan() {
	if w.busy {
		return
	}
	drives, err := disk.Drives()
	w.drives = drives
	values := []string{"Select a USB drive"}
	for _, d := range drives {
		values = append(values, fmt.Sprintf("%s   %.2f GiB   %s", d.Path, float64(d.Bytes)/(1<<30), d.Model))
	}
	w.choice.Configure(tk.Values(values))
	w.choice.Current(0)
	w.selectDrive()
	if err != nil {
		w.status.Configure(tk.Txt(err.Error()))
	} else if len(drives) == 0 {
		w.status.Configure(tk.Txt("Connect a removable USB drive and click Refresh."))
	}
}

func (w *window) selected() (disk.Drive, bool) {
	i, err := strconv.Atoi(w.choice.Current(nil))
	if err != nil || i < 1 || i > len(w.drives) {
		return disk.Drive{}, false
	}
	return w.drives[i-1], true
}

func (w *window) selectDrive() {
	d, selected := w.selected()
	state := "disabled"
	message := "Choose a drive to continue."
	serial := "—"
	if selected {
		if d.Serial != "" {
			serial = d.Serial
		}
		message = d.Unavailable
		if message == "" && d.Sequence != "" {
			message = "Ready. Back up your files before proceeding."
			state = "normal"
		}
	}
	w.serial.Configure(tk.Txt("Serial: " + serial))
	w.status.Configure(tk.Txt(message))
	w.install.Configure(tk.State(state))
	w.update.Configure(tk.State(state))
}

func (w *window) confirm(action string) {
	d, ok := w.selected()
	if !ok || w.busy || d.Unavailable != "" || d.Sequence == "" {
		return
	}
	dialog := tk.App.Toplevel()
	dialog.WmTitle("Confirm " + action)
	body := dialog.TFrame(tk.Padding(22))
	tk.Pack(body, tk.Fill("both"), tk.Expand(true))
	title := "Update boot files?"
	button := "Update"
	if action == "install" {
		title = "Erase the entire USB drive?"
		button = "Erase and install"
	}
	tk.Pack(body.TLabel(tk.Txt(title), tk.Font("TkDefaultFont", 14, "bold")), tk.Anchor("w"))
	details := fmt.Sprintf("%s   %.2f GiB   %s\nSerial: %s", d.Path, float64(d.Bytes)/(1<<30), d.Model, d.Serial)
	tk.Pack(body.TLabel(tk.Txt(details), tk.Wraplength(420)), tk.Anchor("w"), tk.Pady(12))
	var entry *tk.TEntryWidget
	if action == "install" {
		tk.Pack(body.TLabel(tk.Txt("All partitions and files will be lost.\nType ERASE "+d.Path+" to confirm.")), tk.Anchor("w"))
		entry = body.TEntry(tk.Textvariable(""))
		tk.Pack(entry, tk.Fill("x"), tk.Pady(10))
	} else {
		tk.Pack(body.TLabel(tk.Txt("Keep the drive connected until the update finishes.")), tk.Pady(10))
	}
	proceed := body.TButton(tk.Txt(button), tk.Command(func() {
		text := ""
		if entry != nil {
			text = entry.Textvariable()
			if text != "ERASE "+d.Path {
				tk.MessageBox(tk.Parent(dialog), tk.Title("Confirmation required"), tk.Msg("Type ERASE "+d.Path+" exactly."), tk.Icon("warning"))
				return
			}
		}
		tk.Destroy(dialog)
		w.start(d.Target, action, text)
	}))
	cancel := body.TButton(tk.Txt("Cancel"), tk.Command(func() { tk.Destroy(dialog) }))
	tk.Pack(proceed, tk.Side("right"))
	tk.Pack(cancel, tk.Side("right"), tk.Padx(10))
	dialog.Center()
	tk.GrabSet(dialog)
	if entry != nil {
		tk.Focus(entry)
	} else {
		tk.Focus(cancel)
	}
}

func (w *window) start(target disk.Target, action, confirmation string) {
	w.busy = true
	w.choice.Configure(tk.State("disabled"))
	w.refresh.Configure(tk.State("disabled"))
	w.install.Configure(tk.State("disabled"))
	w.update.Configure(tk.State("disabled"))
	w.status.Configure(tk.Txt("Authorizing and preparing " + target.Path + "… Keep the drive connected."))
	w.progress.Configure(tk.Mode("indeterminate"))
	w.progress.Start()
	go func() {
		err := runHelper(target, action, confirmation)
		tk.PostEvent(func() {
			w.progress.Stop()
			w.progress.Configure(tk.Mode("determinate"), tk.Value(0))
			w.busy = false
			w.refresh.Configure(tk.State("normal"))
			w.choice.Configure(tk.State("readonly"))
			w.scan()
			message := "Done. Copy trusted images into /isos/ on MBDATA."
			if err != nil {
				message = err.Error()
			}
			w.status.Configure(tk.Txt(message))
		}, false)
	}()
}
