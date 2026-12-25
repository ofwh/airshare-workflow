package main

import (
	"context"
	"encoding/json"
	"os"
	"strings"
	"time"

	"github.com/ofwh/air-share/src/internal/locale"
	"github.com/ofwh/air-share/src/internal/storage"
)

type item map[string]any

func icon(name string) item {
	return item{"path": "icons/" + name + ".png"}
}

func render(items ...item) error {
	return json.NewEncoder(os.Stdout).Encode(item{"items": items})
}

func renderMessage(title, subtitle string) error {
	return render(item{"title": title, "subtitle": subtitle, "valid": false})
}

func menu(ctx context.Context, query string) error {
	command, rest, _ := strings.Cut(strings.TrimLeft(query, " "), " ")
	command = strings.ToLower(command)
	rest = strings.TrimLeft(rest, " ")
	share := item{"icon": icon("upload"), "title": locale.Text("Share content"), "subtitle": locale.Text("Share clipboard text, images or files"), "arg": []string{"share", "clipboard"}, "autocomplete": "share "}
	ls := item{"icon": icon("download"), "title": locale.Text("Shared content"), "subtitle": locale.Text("Browse content shared by your devices"), "valid": false, "autocomplete": "ls "}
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
		return render(item{"icon": icon("clipboard"), "title": locale.Text("Share content"), "subtitle": rest, "arg": []string{"share", "text", rest}})
	case "ls", "save", "copy", "delete":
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
	return renderMessage(locale.Text("Unknown command"), locale.Text("Use share, ls, save, copy, device, delete or reindex"))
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
		if r.Kind == "file" || r.Kind == "files" {
			badge, mode = "file", "file"
			title = r.Filename
			if title == "" {
				title = r.Preview
			}
			if r.Count > 1 && r.Preview != "" {
				title += ", " + r.Preview
			}
		}
		if title == "" {
			title = locale.Text("Clipboard text")
			if r.Kind == "file" {
				title = locale.Text("Files")
			}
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
		case "delete":
			title = locale.Text("Delete shared content")
		}
		detail := r.Name + " · " + r.Sent.Local().Format("2006-01-02 15:04:05")
		expected := item{"AIR_SHARE_EXPECTED_ETAG": r.ETag, "AIR_SHARE_EXPECTED_SENT": r.Sent.UTC().Format(time.RFC3339Nano)}
		if command == "save" {
			detail = locale.Text("Download files") + " · " + detail
		}
		if command == "copy" {
			detail = locale.Text("Copy to clipboard") + " · " + detail
		}
		row := item{
			"icon":  icon(badge),
			"title": title, "subtitle": detail, "match": match,
			"arg":       []string{"get", mode, "--device", r.ID},
			"variables": expected,
		}
		if command == "delete" {
			if query == r.ID {
				row["title"] = locale.Format("Confirm deletion · %s", r.Name)
				row["subtitle"] = locale.Text("Delete shared content") + " · " + r.ID
				row["arg"] = []string{"delete", r.ID}
			} else {
				delete(row, "arg")
				row["valid"] = false
				row["autocomplete"] = "delete " + r.ID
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
				"arg":       []string{"delete", r.ID},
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
