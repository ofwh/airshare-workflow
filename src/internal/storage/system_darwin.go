package storage

import (
	"context"
	"os/exec"
	"strings"
	"time"
)

const platform = "macOS"

func systemValue(path string, args ...string) string {
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, path, args...)
	cmd.Env = []string{"LC_ALL=C"}
	out, err := cmd.Output()
	if err != nil {
		return ""
	}
	return strings.TrimSpace(string(out))
}

func computerName() string { return systemValue("/usr/sbin/scutil", "--get", "ComputerName") }
func osVersion() string    { return systemValue("/usr/bin/sw_vers", "-productVersion") }
