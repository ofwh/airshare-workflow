package storage

import (
	"os"
	"strings"

	"golang.org/x/sys/unix"
)

const platform = "Linux"

func computerName() string {
	data, _ := os.ReadFile("/etc/machine-info")
	return releaseValue(data, "PRETTY_HOSTNAME")
}

func releaseValue(data []byte, key string) string {
	for line := range strings.SplitSeq(string(data), "\n") {
		if value, ok := strings.CutPrefix(line, key+"="); ok {
			return strings.Trim(value, `"'`)
		}
	}
	return ""
}

func osVersion() string {
	data, _ := os.ReadFile("/etc/os-release")
	if version := releaseValue(data, "VERSION_ID"); version != "" {
		return version
	}
	var info unix.Utsname
	if unix.Uname(&info) == nil {
		return unix.ByteSliceToString(info.Release[:])
	}
	return ""
}
