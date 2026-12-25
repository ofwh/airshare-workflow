package main

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/ofwh/air-share/src/internal/clipboard"
	"github.com/ofwh/air-share/src/internal/locale"
	"github.com/ofwh/air-share/src/internal/progress"
	"github.com/ofwh/air-share/src/internal/storage"
	"github.com/ofwh/air-share/src/internal/transfer"
)

const usage = `air-share share [clipboard | text TEXT | stdin | file PATH... | content PATH]
air-share get [auto | clipboard | file | stdout] [--device ID | --legacy]
air-share device
air-share ls
air-share reindex
air-share delete ID`

func expand(path string) (string, error) {
	if path == "~" || strings.HasPrefix(path, "~/") {
		home, err := os.UserHomeDir()
		if err != nil {
			return "", err
		}
		return filepath.Join(home, path[1:]), nil
	}
	return path, nil
}

func share(ctx context.Context, s *storage.Store, args []string) error {
	var src io.Reader
	var name string
	var paths []string
	asText := false
	switch {
	case len(args) == 0 || len(args) == 1 && args[0] == "clipboard":
		content, err := clipboard.Read()
		if err != nil {
			return err
		}
		paths = content.Paths
		if len(paths) == 0 {
			src = bytes.NewReader(content.Data)
			name = content.Name
		}
	case len(args) == 1 && args[0] == "stdin":
		src = os.Stdin
	case len(args) == 2 && args[0] == "text":
		src = strings.NewReader(args[1])
	case len(args) >= 2 && args[0] == "file", len(args) == 2 && args[0] == "content":
		for _, arg := range args[1:] {
			path, err := expand(arg)
			if err != nil {
				return err
			}
			paths = append(paths, path)
		}
		asText = args[0] == "content"
	default:
		return errors.New(usage)
	}
	if len(paths) > 1 {
		name = filepath.Base(paths[0])
	} else if len(paths) == 1 {
		path := paths[0]
		info, err := os.Stat(path)
		if err != nil {
			return err
		}
		if !info.Mode().IsRegular() {
			return errors.New("Folders are not supported")
		}
		file, err := os.Open(path)
		if err != nil {
			return err
		}
		defer file.Close()
		src = file
		if !asText {
			name = filepath.Base(path)
		}
	}

	tracker := progress.Start("Uploading")
	defer tracker.Close()
	tracker.Name(name)

	// A seekable body allows signed S3 requests and retries without buffering files in RAM.
	tmp, err := os.CreateTemp("", "air-share-*")
	if err != nil {
		return err
	}
	defer os.Remove(tmp.Name())
	defer tmp.Close()
	password := os.Getenv("AIR_SHARE_PASSWORD")
	var snippet bytes.Buffer
	preview := ""
	if name == "" {
		src = io.MultiReader(io.TeeReader(io.LimitReader(src, 512), &snippet), src)
	}
	if len(paths) > 1 {
		for _, path := range paths[1:] {
			next := filepath.Base(path)
			if len(preview)+len(next) > 128 {
				preview += "…"
				break
			}
			if preview != "" {
				preview += ", "
			}
			preview += next
		}
		err = transfer.EncodeBatch(tmp, paths, password)
	} else {
		err = transfer.Encode(tmp, src, name, password)
	}
	if err != nil {
		return err
	}
	size, err := tmp.Seek(0, io.SeekCurrent)
	if err != nil {
		return err
	}
	if size > 5<<30 {
		return errors.New("The upload exceeds 5 GiB")
	}
	if _, err = tmp.Seek(0, io.SeekStart); err != nil {
		return err
	}
	if snippet.Len() > 0 {
		chars := []rune(strings.Join(strings.Fields(strings.ToValidUTF8(snippet.String(), "")), " "))
		if len(chars) > 80 {
			preview = string(chars[:80]) + "…"
		} else {
			preview = string(chars)
		}
	}
	if err = s.Put(ctx, tmp, name, preview, password, len(paths), tracker); err != nil {
		return err
	}
	fmt.Println(locale.Text("Content shared"))
	return nil
}

func get(ctx context.Context, s *storage.Store, args []string) error {
	mode := "auto"
	id := ""
	legacy := false
	if n := len(args); n >= 2 && args[n-2] == "--device" {
		id = args[n-1]
		if id == "" {
			return errors.New("Enter a device ID")
		}
		args = args[:n-2]
	} else if n >= 1 && args[n-1] == "--legacy" {
		legacy = true
		args = args[:n-1]
	}
	if len(args) > 1 {
		return errors.New(usage)
	}
	if len(args) == 1 {
		mode = args[0]
	}
	switch mode {
	case "auto", "clipboard", "file", "stdout":
	default:
		return errors.New(usage)
	}
	tracker := progress.Start("Downloading")
	defer tracker.Close()
	body, err := s.Get(ctx, id, legacy, os.Getenv("AIR_SHARE_EXPECTED_ETAG"), os.Getenv("AIR_SHARE_EXPECTED_SENT"), tracker)
	if err != nil {
		return err
	}
	defer body.Close()
	name, src, err := transfer.Decode(body, os.Getenv("AIR_SHARE_PASSWORD"), body.Descriptor)
	if err != nil {
		return err
	}
	tracker.Name(name)
	if mode == "stdout" {
		_, err = io.Copy(os.Stdout, src)
		return err
	}
	if body.Count > 1 && mode == "clipboard" {
		return errors.New("Save the files instead of copying as text")
	}
	if mode == "clipboard" || mode == "auto" && name == "" {
		data, err := transfer.Text(src)
		if err != nil {
			return err
		}
		if err = clipboard.Write(data); err != nil {
			return err
		}
		fmt.Println(locale.Text("Copied to clipboard"))
		return nil
	}
	if name == "" {
		name = "air-share.txt"
	}
	dir := strings.TrimSpace(os.Getenv("AIR_SHARE_DIR"))
	if dir == "" {
		dir = "~/Downloads"
	}
	dir, err = expand(dir)
	if err != nil {
		return err
	}
	if body.Count > 1 {
		if err = transfer.SaveBatch(dir, src, body.Count); err != nil {
			return err
		}
	} else if _, err = transfer.Save(dir, name, src); err != nil {
		return err
	}
	fmt.Println(locale.Format("Files downloaded to %s", dir))
	return nil
}

func run(args []string) error {
	if len(args) == 0 || args[0] == "--help" || args[0] == "-h" {
		fmt.Println(usage)
		return nil
	}
	if args[0] == "device" && len(args) == 1 {
		id, name, err := storage.LocalDevice()
		if err != nil {
			return err
		}
		fmt.Println(id, name)
		return nil
	}
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Minute)
	defer cancel()
	if args[0] == "alfred-menu" {
		return menu(ctx, strings.Join(args[1:], " "))
	}
	s, err := storage.New()
	if err != nil {
		return err
	}
	switch args[0] {
	case "share":
		return share(ctx, s, args[1:])
	case "get":
		return get(ctx, s, args[1:])
	case "reindex":
		if len(args) != 1 {
			return errors.New(usage)
		}
		if err := s.Reindex(ctx); err != nil {
			return err
		}
		fmt.Println(locale.Text("Device list updated"))
		return nil
	case "ls", "list":
		if len(args) != 1 {
			return errors.New(usage)
		}
		records, err := s.List(ctx)
		if err != nil {
			return err
		}
		return json.NewEncoder(os.Stdout).Encode(records)
	case "delete":
		if len(args) != 2 {
			return errors.New(usage)
		}
		if err := s.Delete(ctx, args[1], os.Getenv("AIR_SHARE_EXPECTED_ETAG"), os.Getenv("AIR_SHARE_EXPECTED_SENT")); err != nil {
			return err
		}
		fmt.Println(locale.Text("Share content removed"))
		return nil
	default:
		return errors.New(usage)
	}
}

func main() {
	// An explicitly empty AIR_SHARE_PASSWORD disables the legacy password.
	if os.Getenv("alfred_workflow_bundleid") == "" {
		for _, suffix := range []string{"PASSWORD", "DEVICE_NAME", "DIR"} {
			key := "AIR_SHARE_" + suffix
			if _, set := os.LookupEnv(key); !set {
				if value, ok := os.LookupEnv("SHARE_" + suffix); ok {
					if err := os.Setenv(key, value); err != nil {
						fmt.Fprintln(os.Stderr, "Could not load the previous settings")
						os.Exit(1)
					}
				}
			}
		}
	}
	writingClipboard := len(os.Args) > 2 && os.Args[1] == "get" && os.Args[2] == "clipboard"
	if len(os.Args) > 1 && !writingClipboard {
		progress.NotifyStart(os.Args[1])
	}
	if err := run(os.Args[1:]); err != nil {
		if os.Args[1] == "alfred-menu" {
			renderMessage(locale.Text("Loading failed"), locale.Reason(err))
			return
		}
		reason := locale.Reason(err)
		if os.Getenv("alfred_workflow_bundleid") == "" && reason != err.Error() {
			reason += " (" + err.Error() + ")"
		}
		message := map[string]string{"share": "Sharing failed · %s", "get": "Download failed · %s", "delete": "Deletion failed · %s", "reindex": "Index update failed · %s"}[os.Args[1]]
		if writingClipboard {
			message = "Clipboard write failed · %s"
		}
		if err.Error() == "Incorrect password" || err.Error() == "Enter the encryption password" {
			message = "Decryption failed · %s"
		}
		if message == "" {
			message = "AirShare failed · %s"
		}
		fmt.Fprintln(os.Stderr, locale.Format(message, reason))
		os.Exit(1)
	}
}
