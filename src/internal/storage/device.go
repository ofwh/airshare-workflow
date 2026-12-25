package storage

import (
	"crypto/rand"
	"encoding/hex"
	"errors"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"unicode"
	"unicode/utf8"
)

func validID(id string) bool {
	if len(id) != 32 || strings.ToLower(id) != id {
		return false
	}
	_, err := hex.DecodeString(id)
	return err == nil
}

func validLabel(name string) bool {
	return name != "" && len(name) <= 256 && utf8.ValidString(name) && strings.IndexFunc(name, unicode.IsControl) < 0
}

// Keep identity outside Alfred preferences so syncing workflows does not sync IDs.
func LocalDevice() (string, string, error) {
	name := strings.TrimSpace(os.Getenv("AIR_SHARE_DEVICE_NAME"))
	if name == "" {
		name = computerName()
		if !validLabel(name) {
			name, _ = os.Hostname()
		}
	}
	if !validLabel(name) {
		return "", "", errors.New("Enter a valid device name")
	}
	dir, err := os.UserConfigDir()
	// Windows user configuration may roam between domain machines.
	if runtime.GOOS == "windows" {
		dir = os.Getenv("LOCALAPPDATA")
		if dir == "" {
			return "", "", errors.New("LOCALAPPDATA is missing")
		}
		err = nil
	}
	if err != nil {
		return "", "", err
	}
	legacy := filepath.Join(dir, "share-workflow", "device-id")
	dir = filepath.Join(dir, "air-share")
	path := filepath.Join(dir, "device-id")
	data, err := os.ReadFile(path)
	if errors.Is(err, os.ErrNotExist) {
		// Copy the previous identity once without changing older installations.
		previous, readErr := os.ReadFile(legacy)
		id := strings.TrimSpace(string(previous))
		switch {
		case errors.Is(readErr, os.ErrNotExist):
			var raw [16]byte
			rand.Read(raw[:])
			id = hex.EncodeToString(raw[:])
		case readErr != nil:
			return "", "", readErr
		case !validID(id):
			return "", "", errors.New("Invalid device ID file at " + legacy)
		}
		if err = os.MkdirAll(dir, 0700); err != nil {
			return "", "", err
		}
		tmp, err := os.CreateTemp(dir, ".id-*")
		if err != nil {
			return "", "", err
		}
		defer os.Remove(tmp.Name())
		_, err = tmp.WriteString(id)
		closeErr := tmp.Close()
		if err != nil {
			return "", "", err
		}
		if closeErr != nil {
			return "", "", closeErr
		}
		// Concurrent first launches must all use the same winning ID.
		if err = os.Link(tmp.Name(), path); err != nil && !errors.Is(err, os.ErrExist) {
			return "", "", err
		}
		data, err = os.ReadFile(path)
	}
	if err != nil {
		return "", "", err
	}
	id := strings.TrimSpace(string(data))
	if !validID(id) {
		return "", "", errors.New("Invalid device ID file at " + path)
	}
	return id, name, nil
}
