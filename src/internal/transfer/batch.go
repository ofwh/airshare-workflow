package transfer

import (
	"archive/tar"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
)

// Store only base names. Duplicate names are resolved when publishing.
func EncodeBatch(dst io.Writer, paths []string, password string) error {
	return encodeStream(dst, password, func(w io.Writer) error {
		archive := tar.NewWriter(w)
		remaining := int64(maxFile)
		for _, path := range paths {
			name := filepath.Base(path)
			if !validName(name) {
				return errors.New("Unsupported filename")
			}
			info, err := os.Stat(path)
			if err != nil {
				return err
			}
			if !info.Mode().IsRegular() {
				return errors.New("Folders are not supported")
			}
			remaining -= info.Size()
			if remaining < 0 {
				return errors.New("The upload exceeds 5 GiB")
			}
			if err = archive.WriteHeader(&tar.Header{Name: name, Mode: 0600, Size: info.Size(), Typeflag: tar.TypeReg}); err != nil {
				return err
			}
			f, err := os.Open(path)
			if err != nil {
				return err
			}
			_, err = io.Copy(archive, f)
			f.Close()
			if err != nil {
				return err
			}
		}
		return archive.Close()
	})
}

// Stage all files before publishing so a failed download leaves no partial files.
func SaveBatch(dir string, src io.Reader, count int) error {
	if err := os.MkdirAll(dir, 0700); err != nil {
		return err
	}
	stage, err := os.MkdirTemp(dir, ".air-share-*")
	if err != nil {
		return err
	}
	defer os.RemoveAll(stage)
	archive := tar.NewReader(src)
	var names []string
	remaining := int64(maxFile)
	for {
		h, err := archive.Next()
		if err == io.EOF {
			break
		}
		if err != nil {
			return err
		}
		if len(names) >= count || !validName(h.Name) || h.Typeflag != tar.TypeReg || h.Size > remaining {
			return errors.New("Invalid file batch")
		}
		remaining -= h.Size
		f, err := os.OpenFile(filepath.Join(stage, fmt.Sprint(len(names))), os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0600)
		if err != nil {
			return err
		}
		_, err = io.Copy(f, archive)
		closeErr := f.Close()
		if err != nil {
			return err
		}
		if closeErr != nil {
			return closeErr
		}
		names = append(names, h.Name)
	}
	// TAR may finish before the last authenticated age chunk.
	if _, err = io.Copy(io.Discard, src); err != nil {
		return err
	}
	if len(names) != count {
		return errors.New("Invalid file batch")
	}
	var saved []string
	for i, name := range names {
		path, err := publish(dir, name, filepath.Join(stage, fmt.Sprint(i)))
		if err != nil {
			for j, p := range saved {
				original, _ := os.Stat(filepath.Join(stage, fmt.Sprint(j)))
				current, _ := os.Lstat(p)
				if original != nil && current != nil && os.SameFile(original, current) {
					os.Remove(p)
				}
			}
			return err
		}
		saved = append(saved, path)
	}
	return nil
}
