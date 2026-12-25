// Package transfer encodes text, a file or a file batch per S3 object.
package transfer

import (
	"bufio"
	"bytes"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	"filippo.io/age"
)

const (
	maxNameBytes = 255
	maxText      = 16 << 20
	maxFile      = 5 << 30
	magic        = "SHARE1"
)

func validName(name string) bool {
	return validSharedName(name) && filepath.IsLocal(name)
}

// A name reserved on one OS must not invalidate the shared index.
func validSharedName(name string) bool {
	return name != "" && name != "." && name != ".." && len(name) <= maxNameBytes && utf8.ValidString(name) &&
		!strings.ContainsAny(name, "/\\:") && strings.IndexFunc(name, unicode.IsControl) < 0
}

func copyLimited(dst io.Writer, src io.Reader, limit int64) error {
	n, err := io.Copy(dst, io.LimitReader(src, limit+1))
	if err != nil {
		return err
	}
	if n > limit {
		return errors.New("File size exceeds the limit")
	}
	return nil
}

// Descriptor lives outside the content stream. Missing format means legacy SHARE1.
type Descriptor struct {
	Count      int    `json:"file_count,omitempty"`
	Sealed     string `json:"encrypted_metadata,omitempty"`
	Format     int    `json:"format,omitempty"`
	Filename   string `json:"filename,omitempty"`
	Encryption string `json:"encryption,omitempty"`
}

func (d Descriptor) Valid(kind string) bool {
	if d.Count != 0 {
		return d.Count >= 2 && kind == "files" && d.Format == 2 && d.Sealed == "" && validSharedName(d.Filename) && (d.Encryption == "none" || d.Encryption == "age")
	}
	if d.Sealed != "" {
		return d.Format == 2 && d.Encryption == "age" && kind == "encrypted" && d.Filename == "" && len(d.Sealed) <= 2048
	}
	if kind != "file" && kind != "text" {
		return false
	}
	switch d.Format {
	case 0, 1:
		return d.Filename == "" && d.Encryption == ""
	case 2:
		return (d.Encryption == "none" || d.Encryption == "age") &&
			((kind == "file" && validSharedName(d.Filename)) || (kind == "text" && d.Filename == ""))
	}
	return false
}

func Describe(name, password string) Descriptor {
	d := Descriptor{Format: 2, Filename: name, Encryption: "none"}
	if password != "" {
		d.Encryption = "age"
	}
	return d
}

func Encode(dst io.Writer, src io.Reader, name, password string) error {
	if name != "" && !validName(name) {
		return errors.New("Unsupported filename")
	}
	return encodeStream(dst, password, func(dst io.Writer) error {
		if name == "" {
			data, err := Text(src)
			if err != nil {
				return err
			}
			if _, err = dst.Write(data); err != nil {
				return err
			}
		} else if err := copyLimited(dst, src, maxFile); err != nil {
			return err
		}
		return nil
	})
}

func encodeStream(dst io.Writer, password string, write func(io.Writer) error) error {
	var encrypted io.WriteCloser
	if password != "" {
		r, err := age.NewScryptRecipient(password)
		if err != nil {
			return err
		}
		encrypted, err = age.Encrypt(dst, r)
		if err != nil {
			return err
		}
		dst = encrypted
	}
	if err := write(dst); err != nil {
		return err
	}
	if encrypted != nil {
		return encrypted.Close()
	}
	return nil
}

func Decode(src io.Reader, password string, d Descriptor) (string, io.Reader, error) {
	if d.Format == 2 {
		if d.Encryption == "none" {
			return d.Filename, src, nil
		}
		if password == "" {
			return "", nil, errors.New("Enter the encryption password")
		}
	}
	if password != "" {
		id, err := age.NewScryptIdentity(password)
		if err != nil {
			return "", nil, err
		}
		id.SetMaxWorkFactor(18)
		src, err = age.Decrypt(src, id)
		if err != nil {
			return "", nil, errors.New("Incorrect password")
		}
	}
	if d.Format == 2 {
		return d.Filename, src, nil
	}
	reader := bufio.NewReader(src)
	header, err := reader.ReadSlice('\n')
	if err != nil || string(header) != magic+"\n" {
		return "", nil, errors.New("Cannot read this share. Check the encryption settings")
	}
	line, err := reader.ReadSlice('\n')
	if err != nil {
		return "", nil, errors.New("Damaged share header")
	}
	name := string(line[:len(line)-1])
	if name != "" && !validName(name) {
		return "", nil, errors.New("Invalid filename")
	}
	return name, reader, nil
}

func Text(src io.Reader) ([]byte, error) {
	var b bytes.Buffer
	if err := copyLimited(&b, src, maxText); err != nil {
		return nil, err
	}
	if !utf8.Valid(b.Bytes()) || bytes.IndexByte(b.Bytes(), 0) >= 0 {
		return nil, errors.New("Expected UTF-8 text. Send binary data as a file")
	}
	return b.Bytes(), nil
}

// Publish only after reading the entire stream, including the final age tag.
func Save(dir, name string, src io.Reader) (string, error) {
	if !validName(name) {
		return "", errors.New("Invalid filename")
	}
	if err := os.MkdirAll(dir, 0700); err != nil {
		return "", err
	}
	f, err := os.CreateTemp(dir, ".air-share-*")
	if err != nil {
		return "", err
	}
	defer os.Remove(f.Name())
	err = copyLimited(f, src, maxFile)
	closeErr := f.Close()
	if err != nil {
		return "", err
	}
	if closeErr != nil {
		return "", closeErr
	}
	return publish(dir, name, f.Name())
}

func nameWithSuffix(name, suffix string) string {
	ext := filepath.Ext(name)
	stem := strings.TrimSuffix(name, ext)
	if strings.EqualFold(filepath.Ext(stem), ".tar") && len(stem) > 4 {
		ext = stem[len(stem)-4:] + ext
		stem = stem[:len(stem)-4]
	}
	// A leading dot alone marks a hidden file, not an extension.
	if stem == "" || len(ext)+len(suffix)+utf8.UTFMax > maxNameBytes {
		stem, ext = name, ""
	}
	for len(stem)+len(suffix)+len(ext) > maxNameBytes {
		_, size := utf8.DecodeLastRuneInString(stem)
		stem = stem[:len(stem)-size]
	}
	return stem + suffix + ext
}

// Link atomically so concurrent downloads cannot overwrite one another.
func publish(dir, name, temp string) (string, error) {
	var timestamp string
	for i := 0; i < 10000; i++ {
		candidate := name
		if i > 0 {
			if i == 1 {
				timestamp = time.Now().Format("_20060102150405")
			}
			suffix := timestamp
			if i > 1 {
				suffix += fmt.Sprintf("_%d", i-1)
			}
			candidate = nameWithSuffix(name, suffix)
		}
		path := filepath.Join(dir, candidate)
		err := os.Link(temp, path)
		if errors.Is(err, os.ErrExist) {
			continue
		}
		return path, err
	}
	return "", errors.New("Too many files with the same name")
}
