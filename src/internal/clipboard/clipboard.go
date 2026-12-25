package clipboard

import (
	"bytes"
	"os"
	"os/exec"
	"runtime"
)

func command(write bool) *exec.Cmd {
	switch runtime.GOOS {
	case "darwin":
		name := "pbpaste"
		if write {
			name = "pbcopy"
		}
		cmd := exec.Command("/usr/bin/" + name)
		cmd.Env = append(os.Environ(), "LC_ALL=en_US.UTF-8")
		return cmd
	case "windows":
		script := "[Console]::OutputEncoding=[Text.UTF8Encoding]::new($false); [Console]::Write((Get-Clipboard -Raw))"
		if write {
			script = "[Console]::InputEncoding=[Text.UTF8Encoding]::new($false); Set-Clipboard -Value ([Console]::In.ReadToEnd())"
		}
		return exec.Command("powershell.exe", "-NoProfile", "-NonInteractive", "-Command", script)
	default:
		if os.Getenv("WAYLAND_DISPLAY") != "" {
			if write {
				return exec.Command("wl-copy")
			}
			return exec.Command("wl-paste", "--no-newline")
		}
		mode := "-out"
		if write {
			mode = "-in"
		}
		return exec.Command("xclip", "-selection", "clipboard", mode)
	}
}

// Paths are set only for copied files. Name labels in-memory images.
// Text has neither field and is transferred as UTF-8.
type Content struct {
	Paths []string
	Name  string
	Data  []byte
}

func Write(data []byte) error {
	cmd := command(true)
	cmd.Stdin = bytes.NewReader(data)
	return cmd.Run()
}
