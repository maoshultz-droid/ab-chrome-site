//go:build gtk && cgo

package main

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

func setLogin(path, exe string, on bool) error {
	if !on {
		err := os.Remove(path)
		if os.IsNotExist(err) {
			return nil
		}
		return err
	}
	if !filepath.IsAbs(exe) || strings.ContainsAny(exe, "\r\n") {
		return fmt.Errorf("invalid executable path")
	}
	// Exec is quoted twice: first as an argument, then as a desktop entry string.
	arg := strings.NewReplacer("\\", "\\\\", "\"", "\\\"", "$", "\\$", string(rune(96)), "\\"+string(rune(96)), "%", "%%").Replace(exe)
	arg = strings.ReplaceAll(arg, "\\", "\\\\")
	dir := filepath.Dir(path)
	if err := os.MkdirAll(dir, 0700); err != nil {
		return err
	}
	f, err := os.CreateTemp(dir, ".abchrome-*")
	if err != nil {
		return err
	}
	defer os.Remove(f.Name())
	_, err = fmt.Fprintf(f, "[Desktop Entry]\nType=Application\nName=AB Chrome\nExec=\"%s\" --background\n", arg)
	closeErr := f.Close()
	if err != nil {
		return err
	}
	if closeErr != nil {
		return closeErr
	}
	return os.Rename(f.Name(), path)
}
