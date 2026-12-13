package appupdate

import (
	"archive/zip"
	"errors"
	"io"
	"os"
	"os/exec"
	"path/filepath"
)

func install(c candidate, portable bool) error {
	exe, err := os.Executable()
	if err != nil {
		return err
	}
	dir := filepath.Dir(exe)
	if portable {
		return replacePortable(dir, c.Path)
	}
	// Inno Setup runs as the current user, after the desktop message loop ends.
	cmd := exec.Command(c.Path, "/SILENT", "/SP-", "/NORESTART", "/DIR="+dir)
	if err = cmd.Start(); err != nil {
		return err
	}
	return cmd.Process.Release()
}

func replacePortable(dir, path string) error {
	z, err := zip.OpenReader(path)
	if err != nil {
		return err
	}
	defer z.Close()
	stage, err := os.MkdirTemp(dir, ".ab-update-")
	if err != nil {
		return err
	}
	cleanup := true
	defer func() {
		if cleanup {
			os.RemoveAll(stage)
		}
	}()
	names := []string{"abchrome.exe", "abchrome-windows.exe"}
	for _, name := range names {
		in, err := z.Open(name)
		if err != nil {
			return err
		}
		data, err := io.ReadAll(io.LimitReader(in, maxPackage+1))
		in.Close()
		if err != nil || len(data) > maxPackage || len(data) < 2 || string(data[:2]) != "MZ" {
			return errors.New("invalid portable binary")
		}
		if err = os.WriteFile(filepath.Join(stage, name), data, 0700); err != nil {
			return err
		}
	}
	// Preserve the two originals until both replacements succeed. Never extract
	// arbitrary ZIP paths into the portable directory or touch Data.
	var moved []string
	for _, name := range names {
		dest := filepath.Join(dir, name)
		err = os.Rename(dest, filepath.Join(stage, name+".old"))
		if err == nil {
			moved = append(moved, name)
			err = os.Rename(filepath.Join(stage, name), dest)
		}
		if err != nil {
			for _, old := range moved {
				if restore := os.Rename(filepath.Join(stage, old+".old"), filepath.Join(dir, old)); restore != nil {
					cleanup = false
					err = errors.Join(err, restore)
				}
			}
			return err
		}
	}
	z.Close()
	os.Remove(path)
	// Windows may keep the previous GUI binary locked until process exit.
	return nil
}
