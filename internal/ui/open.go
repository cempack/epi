package ui

import (
	"net/url"
	"os/exec"
	"path/filepath"
)

// openFile opens a file or URL in its default application.
func openFile(path string) error {
	return exec.Command("xdg-open", path).Start()
}

// revealFile shows a file selected in its folder in the file manager,
// through the freedesktop FileManager1 interface (Nautilus, Dolphin, Nemo,
// Thunar…). Without it, the folder opens with nothing selected; the bool
// says whether the file could be selected.
func revealFile(path string) (bool, error) {
	abs, err := filepath.Abs(path)
	if err != nil {
		return false, err
	}
	uri := (&url.URL{Scheme: "file", Path: abs}).String()
	if dbus, err := exec.LookPath("dbus-send"); err == nil {
		show := exec.Command(dbus, "--session", "--print-reply", "--dest=org.freedesktop.FileManager1",
			"--type=method_call", "/org/freedesktop/FileManager1", "org.freedesktop.FileManager1.ShowItems",
			"array:string:"+uri, "string:")
		if show.Run() == nil {
			return true, nil
		}
	}
	return false, openFile(filepath.Dir(abs))
}
