package config

import (
	_ "embed"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
)

//go:embed defaults/settings-init.json
var initSettings []byte

// InitTemplate is the file `onlybash config init` writes.
func InitTemplate() []byte { return initSettings }

// ErrSettingsExist is returned by InitSettings when the file is there.
var ErrSettingsExist = errors.New("settings file already exists")

// InitSettings writes the starter settings file to the user settings path
// only when no file is there: an existing file is never touched. It is
// written 0600, as it may come to hold keys.
func InitSettings() (string, error) {
	path := SettingsPath()
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		return path, err
	}
	f, err := os.OpenFile(path, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o600)
	if errors.Is(err, fs.ErrExist) {
		return path, fmt.Errorf("%w: %s (left unchanged; `onlybash config init --print` shows the template)", ErrSettingsExist, path)
	}
	if err != nil {
		return path, err
	}
	if _, err := f.Write(initSettings); err != nil {
		f.Close()
		return path, err
	}
	return path, f.Close()
}
