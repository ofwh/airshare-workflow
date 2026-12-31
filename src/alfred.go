package main

import (
	"context"
	"encoding/json"
	"os"
	"os/exec"
	"runtime"
	"strings"
	"time"

	"github.com/ofwh/air-share/src/internal/locale"
	"github.com/ofwh/air-share/src/internal/storage"
)

func notifyTransferStart(command string) {
	const bundle = "com.github.ofwh.air-share"
	if runtime.GOOS != "darwin" || os.Getenv("alfred_workflow_bundleid") != bundle {
		return
	}
	var message string
	switch command {
	case "share":
		message = locale.Text("Sharing content…")
	case "get":
		message = locale.Text("Downloading files…")
	default:
		return
	}
	const script = `on run argv
  tell application id "com.runningwithcrayons.Alfred" to run trigger "transfer-start" in workflow "` + bundle + `" with argument (item 1 of argv)
end run`
	// A notification failure must not interrupt the transfer.
	_ = exec.Command("/usr/bin/osascript", "-e", script, message).Run()
}

type item map[string]any

func icon(name string) item {
	return item{"path": "icons/" + name + ".png"}
}

func render(items ...item) error {
	if items == nil {
		items = []item{}
	}
	return json.NewEncoder(os.Stdout).Encode(item{"items": items})
}

func renderMessage(title, subtitle string) error {
	return render(item{"title": title, "subtitle": subtitle, "valid": false})
}

func sharedContentItem() item {
	return item{
		"icon":     icon("download"),
		"title":    "AirShare · " + locale.Text("Shared Content"),
		"subtitle": locale.Text("Browse, copy or download shared content"),
		"valid":    false, "autocomplete": " ls ",
	}
}

func quickShareItem(message string) item {
	message = strings.TrimPrefix(message, " ")
	arg := []string{"share", "clipboard"}
	subtitle := "Share clipboard text, images, files or a custom message"
	if message != "" {
		arg = []string{"share", "text", message}
		subtitle = "Share “" + message + "”"
	}
	return item{
		"icon":     icon("upload"),
		"title":    "AirShare · Quick Share Content",
		"subtitle": subtitle,
		"arg":      arg,
	}
}

func menu(ctx context.Context, query string) error {
	// Alfred passes the exact suffix of "as", including the menu's leading space.
	suffix, message, hasSpace := strings.Cut(query, " ")
	switch strings.ToLower(suffix) {
	case "":
		if hasSpace {
			return commandMenu(ctx, message)
		}
		main := item{"title": "AirShare", "subtitle": "Share and access content across your devices", "valid": false, "autocomplete": " "}
		browse := item{"icon": icon("download"), "title": "AirShare · Show Shared Content", "subtitle": "View the latest shares from all your devices", "valid": false, "autocomplete": "r"}
		return render(main, sharedContentItem(), quickShareItem(""), browse)
	case "s":
		return render(quickShareItem(message))
	case "r":
		return devices(ctx, "ls", message)
	default:
		return render()
	}
}

func commandMenu(ctx context.Context, query string) error {
	command, rest, _ := strings.Cut(strings.TrimLeft(query, " "), " ")
	command = strings.ToLower(command)
	rest = strings.TrimLeft(rest, " ")
	share := item{"icon": icon("upload"), "title": "AirShare · " + locale.Text("Share Content"), "subtitle": locale.Text("Share text, images or files from your clipboard"), "arg": []string{"share", "clipboard"}, "autocomplete": " share "}
	ls := sharedContentItem()
	switch command {
	case "":
		return render(share, ls)
	case "share":
		if rest == "" {
			return render(share)
		}
		mode, path, hasPath := strings.Cut(rest, " ")
		if hasPath && (mode == "file" || mode == "content") {
			title := locale.Text("Share files")
			badge := "file"
			if mode == "content" {
				title = locale.Text("Share file contents as text")
				badge = "clipboard"
			}
			path = strings.TrimSpace(path)
			if path == "" {
				return renderMessage(title, locale.Text("Enter a file path"))
			}
			return render(item{"icon": icon(badge), "title": title, "subtitle": path, "arg": []string{"share", mode, path}})
		}
		return render(item{"icon": icon("clipboard"), "title": share["title"], "subtitle": rest, "arg": []string{"share", "text", rest}})
	case "ls", "save", "copy", "rm":
		return devices(ctx, command, rest)
	case "reindex":
		return render(item{"title": locale.Text("Refresh device list"), "subtitle": locale.Text("Find existing shares in this folder"), "arg": "reindex"})
	case "device":
		return render(item{"title": locale.Text("Show device ID"), "arg": "device"})
	}
	if strings.HasPrefix("share", command) {
		return render(share)
	}
	if strings.HasPrefix("ls", command) {
		return render(ls)
	}
	return renderMessage(locale.Text("Unknown command"), locale.Text("Use share, ls, save, copy, device, rm or reindex"))
}

func devices(ctx context.Context, command, query string) error {
	s, err := storage.New()
	if err != nil {
		return err
	}
	records, err := s.List(ctx)
	if err != nil {
		return err
	}
	if len(records) == 0 {
		return renderMessage(locale.Text("No shared content"), locale.Text("Share content with AirShare first"))
	}
	items := make([]item, 0, len(records))
	query = strings.ToLower(strings.TrimSpace(query))
	for _, r := range records {
		badge, mode := "clipboard", "clipboard"
		title := r.Preview
		kind := locale.Text("Clipboard")
		if r.Kind == "file" || r.Kind == "files" {
			badge, mode = "file", "file"
			kind = locale.Text("File")
			title = r.Filename
			if r.Count > 1 {
				kind = locale.Format("Files (%d)", r.Count)
				if title != "" && r.Preview != "" {
					title += ", " + r.Preview
				}
			}
			if title == "" {
				title = r.Preview
			}
			if title == "" {
				title = locale.Text("Files")
			}
		} else if title == "" {
			title = locale.Text("Clipboard text")
		}
		match := r.Name + " " + r.ID + " " + title
		if !strings.Contains(strings.ToLower(match), query) {
			continue
		}
		switch command {
		case "save":
			mode = "file"
		case "copy":
			mode = "clipboard"
		case "rm":
			title = locale.Text("Delete shared content")
		}
		detail := r.Name + " · " + r.Sent.Local().Format("2006-01-02 15:04:05")
		expected := item{"AIR_SHARE_EXPECTED_ETAG": r.ETag, "AIR_SHARE_EXPECTED_SENT": r.Sent.UTC().Format(time.RFC3339Nano)}
		switch command {
		case "ls":
			detail = kind + " · " + detail
		case "save":
			detail = locale.Text("Download files") + " · " + detail
		case "copy":
			detail = locale.Text("Copy to clipboard") + " · " + detail
		}
		row := item{
			"icon":  icon(badge),
			"title": title, "subtitle": detail, "match": match,
			"arg":       []string{"get", mode, "--device", r.ID},
			"variables": expected,
		}
		if command == "rm" {
			if query == r.ID {
				row["title"] = locale.Format("Confirm deletion · %s", r.Name)
				row["subtitle"] = locale.Text("Delete shared content") + " · " + r.ID
				row["arg"] = []string{"rm", r.ID}
			} else {
				delete(row, "arg")
				row["valid"] = false
				row["autocomplete"] = " rm " + r.ID
				row["subtitle"] = detail
			}
		} else if r.Kind == "locked" {
			row["title"] = locale.Text("Unable to decrypt")
			row["subtitle"] = r.Name + " · " + locale.Text("Check your encryption password")
			row["valid"] = false
			delete(row, "arg")
		} else if command == "copy" && r.Count > 1 {
			row["valid"] = false
			row["subtitle"] = r.Name + " · " + locale.Text("Save the files instead of copying as text")
			delete(row, "arg")
		}
		if command == "ls" {
			remove := item{
				"valid":     true,
				"arg":       []string{"rm", r.ID},
				"variables": expected,
				"subtitle":  locale.Text("Delete shared content"),
			}
			row["mods"] = item{"ctrl": remove, "alt": remove}
		}
		items = append(items, row)
	}
	if len(items) == 0 {
		return renderMessage(locale.Text("No matching content"), locale.Text("Search by device name or ID"))
	}
	return render(items...)
}
