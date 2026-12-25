package storage

import (
	"fmt"
	"os"

	"golang.org/x/sys/windows"
)

const platform = "Windows"

func computerName() string { return os.Getenv("COMPUTERNAME") }
func osVersion() string {
	v := windows.RtlGetVersion()
	return fmt.Sprintf("%d.%d.%d", v.MajorVersion, v.MinorVersion, v.BuildNumber)
}
