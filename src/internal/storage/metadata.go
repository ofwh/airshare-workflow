package storage

import (
	"bytes"
	"encoding/base64"
	"encoding/json"
	"errors"
	"io"
	"os"
	"time"

	"github.com/ofwh/air-share/src/internal/transfer"
)

// Bind the private details to the device and this particular upload.
type contentMetadata struct {
	Count    int       `json:"file_count,omitempty"`
	Device   string    `json:"device_id"`
	Sent     time.Time `json:"sent_at"`
	Kind     string    `json:"type"`
	Filename string    `json:"filename,omitempty"`
	Preview  string    `json:"preview,omitempty"`
}

func sealMetadata(sender Sender, d transfer.Descriptor, preview, password string) (string, error) {
	var plain, sealed bytes.Buffer
	enc := json.NewEncoder(&plain)
	enc.SetEscapeHTML(false)
	if err := enc.Encode(contentMetadata{Device: sender.ID, Sent: sender.Sent, Kind: sender.Kind, Filename: d.Filename, Count: d.Count, Preview: preview}); err != nil {
		return "", err
	}
	if err := transfer.Encode(&sealed, &plain, "", password); err != nil {
		return "", err
	}
	return base64.RawURLEncoding.EncodeToString(sealed.Bytes()), nil
}

func (r *Record) unlock() error {
	if r.Sealed == "" {
		return nil
	}
	data, err := base64.RawURLEncoding.DecodeString(r.Sealed)
	if err != nil {
		return errors.New("Invalid encrypted metadata")
	}
	_, reader, err := transfer.Decode(bytes.NewReader(data), os.Getenv("AIR_SHARE_PASSWORD"), r.Descriptor)
	if err != nil {
		return err
	}
	// Read through the final authentication tag before displaying any details.
	plain, err := io.ReadAll(reader)
	if err != nil {
		return err
	}
	var private contentMetadata
	d := r.Descriptor
	d.Sealed = ""
	if err = json.Unmarshal(plain, &private); err != nil || private.Device != r.ID || !private.Sent.Equal(r.Sent) {
		return errors.New("Share metadata mismatch")
	}
	d.Filename, d.Count = private.Filename, private.Count
	if !d.Valid(private.Kind) {
		return errors.New("Invalid share metadata")
	}
	r.Descriptor = d
	r.Kind, r.Preview = private.Kind, private.Preview
	return nil
}
