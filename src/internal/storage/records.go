package storage

import (
	"context"
	"encoding/base64"
	"errors"
	"fmt"
	"io"
	"strconv"
	"strings"
	"time"

	"github.com/aws/aws-sdk-go-v2/aws"
	"github.com/aws/aws-sdk-go-v2/service/s3"
	"github.com/ofwh/air-share/src/internal/progress"
	"github.com/ofwh/air-share/src/internal/transfer"
)

// Sender contains the public fields shared by the index and object metadata.
type Sender struct {
	ID        string    `json:"device_id"`
	Name      string    `json:"device_name"`
	Platform  string    `json:"platform,omitempty"`
	OSVersion string    `json:"os_version,omitempty"`
	Kind      string    `json:"type"`
	Key       string    `json:"key"`
	Sent      time.Time `json:"sent_at"`
}

type Record struct {
	Sender
	transfer.Descriptor
	Updated       time.Time `json:"updated_at"`
	ETag          string    `json:"etag"`
	Preview       string    `json:"preview,omitempty"`
	LegacySidecar bool      `json:"legacy_sidecar,omitempty"`
}

func (s *Store) prefix() string {
	if s.key == "" {
		return "devices/"
	}
	return s.key + "/devices/"
}

func (s *Store) deviceKey(id string) (string, error) {
	if !validID(id) {
		return "", errors.New("Enter the full 32-character device ID")
	}
	key := s.prefix() + id
	if len(key) > 1024 {
		return "", errors.New("The S3 path exceeds 1024 bytes")
	}
	return key, nil
}

// Put mirrors the descriptor in object metadata for index recovery.
func (s *Store) Put(ctx context.Context, body io.ReadSeeker, filename, preview, password string, count int, tracker *progress.Tracker) error {
	id, name, err := LocalDevice()
	if err != nil {
		return err
	}
	key, err := s.deviceKey(id)
	if err != nil {
		return err
	}
	// Check the index before replacing an existing payload.
	idx, err := s.readIndex(ctx)
	if err != nil {
		return err
	}
	d := transfer.Describe(filename, password)
	kind := "text"
	if count > 1 {
		d.Count = count
		kind = "files"
	} else if d.Filename != "" {
		kind = "file"
	}
	// System details are informational. Missing values never prevent sharing.
	version := osVersion()
	if !validLabel(version) {
		version = "unknown"
	}
	sender := Sender{
		ID: id, Name: name, Platform: platform, OSVersion: version,
		Kind: kind, Key: key, Sent: time.Now().UTC(),
	}
	sent := sender.Sent.Format(time.RFC3339Nano)
	if password != "" {
		d.Sealed, err = sealMetadata(sender, d, preview, password)
		if err != nil {
			return err
		}
		sender.Kind = "encrypted"
		d.Filename, preview, d.Count = "", "", 0
	}
	metadata := map[string]string{
		"share-format": strconv.Itoa(d.Format),
		"encryption":   d.Encryption,
		"device-id":    sender.ID,
		"platform":     sender.Platform,
		"os-version":   base64.RawURLEncoding.EncodeToString([]byte(sender.OSVersion)),
		"device-name":  base64.RawURLEncoding.EncodeToString([]byte(sender.Name)),
		"kind":         sender.Kind,
		"sent-at":      sent,
	}
	if d.Sealed != "" {
		metadata["encrypted-metadata"] = d.Sealed
	} else if d.Filename != "" {
		metadata["filename"] = base64.RawURLEncoding.EncodeToString([]byte(d.Filename))
	}
	if d.Count > 1 {
		metadata["file-count"] = strconv.Itoa(d.Count)
	}
	result, err := s.client.PutObject(ctx, &s3.PutObjectInput{
		Bucket: &s.bucket, Key: &key, Body: body, CacheControl: aws.String("no-store"),
		Metadata: metadata,
	}, monitor(tracker))
	if err != nil {
		return err
	}
	err = s.updateIndex(ctx, idx, func(idx *deviceIndex) error {
		// Another upload from this device may have finished during a retry.
		current, err := s.lookup(ctx, id)
		if err != nil {
			return err
		}
		if current.Descriptor != d || current.Kind != sender.Kind || current.ETag != aws.ToString(result.ETag) || !current.Sent.Equal(sender.Sent) {
			return errors.New("A newer share has replaced this upload")
		}
		current.Preview = preview
		current.LegacySidecar = idx.Devices[id].LegacySidecar
		idx.Devices[id] = current
		return nil
	})
	if err != nil {
		return fmt.Errorf("Content uploaded but devices.json was not updated. Run air-share reindex: %w", err)
	}
	return nil
}

const senderSuffix = ".json"

func descriptor(m map[string]string) (transfer.Descriptor, error) {
	format, err := strconv.Atoi(m["share-format"])
	filename, decodeErr := base64.RawURLEncoding.DecodeString(m["filename"])
	d := transfer.Descriptor{Sealed: m["encrypted-metadata"], Format: format, Filename: string(filename), Encryption: m["encryption"]}
	if n := m["file-count"]; n != "" {
		count, e := strconv.Atoi(n)
		if e != nil || count < 2 {
			return transfer.Descriptor{}, errors.New("Invalid share metadata")
		}
		d.Count = count
	}
	if err != nil || format == 0 || decodeErr != nil || !d.Valid(m["kind"]) || (d.Encryption == "age" && d.Sealed == "") {
		return transfer.Descriptor{}, errors.New("Invalid share metadata")
	}
	return d, nil
}

func (s *Store) lookup(ctx context.Context, id string) (Record, error) {
	key, err := s.deviceKey(id)
	if err != nil {
		return Record{}, err
	}
	h, err := s.client.HeadObject(ctx, &s3.HeadObjectInput{Bucket: &s.bucket, Key: &key})
	if err != nil {
		return Record{}, err
	}
	m := h.Metadata
	name, decodeErr := base64.RawURLEncoding.DecodeString(m["device-name"])
	sent, timeErr := time.Parse(time.RFC3339Nano, m["sent-at"])
	d, metadataErr := descriptor(m)
	if metadataErr != nil || decodeErr != nil || !validLabel(string(name)) || timeErr != nil ||
		aws.ToString(h.ETag) == "" {
		return Record{}, fmt.Errorf("Invalid share record for device %s", id)
	}
	version, _ := base64.RawURLEncoding.DecodeString(m["os-version"])
	return Record{
		Descriptor: d,
		Sender: Sender{ID: id, Name: string(name), Kind: m["kind"], Key: key,
			Platform: m["platform"], OSVersion: string(version),
			Sent: sent}, Updated: aws.ToTime(h.LastModified), ETag: *h.ETag,
	}, nil
}

func (s *Store) scan(ctx context.Context) (*deviceIndex, error) {
	prefix := s.prefix()
	pages := s3.NewListObjectsV2Paginator(s.client, &s3.ListObjectsV2Input{Bucket: &s.bucket, Prefix: &prefix})
	idx := &deviceIndex{Version: 1, Devices: make(map[string]Record)}
	sidecars := make(map[string]bool)
	for pages.HasMorePages() {
		page, err := pages.NextPage(ctx)
		if err != nil {
			return nil, err
		}
		for _, obj := range page.Contents {
			id, ok := strings.CutPrefix(aws.ToString(obj.Key), prefix)
			if key, found := strings.CutSuffix(id, senderSuffix); ok && found && validID(key) {
				sidecars[key] = true
			}
			if !ok || !validID(id) {
				continue
			}
			record, err := s.lookup(ctx, id)
			if err != nil {
				if isMissing(err) {
					continue
				}
				return nil, err
			}
			idx.Devices[id] = record
		}
	}
	for id, r := range idx.Devices {
		r.LegacySidecar = sidecars[id]
		idx.Devices[id] = r
	}
	return idx, nil
}

type Download struct {
	io.ReadCloser
	transfer.Descriptor
}

func (r Record) matchesSelection(etag, sent string) bool {
	return (etag == "" || etag == r.ETag) &&
		(sent == "" || sent == r.Sent.UTC().Format(time.RFC3339Nano))
}

func (s *Store) Get(ctx context.Context, id string, legacy bool, expected, expectedSent string, tracker *progress.Tracker) (*Download, error) {
	key := s.key
	var record Record
	if legacy {
		if key == "" {
			key = "share/latest"
		}
	} else {
		records, err := s.records(ctx)
		if err != nil {
			return nil, err
		}
		for _, r := range records {
			if id == "" || id == r.ID {
				record = r
				break
			}
		}
		if record.ID == "" {
			return nil, errors.New("No matching share")
		}
		if !record.matchesSelection(expected, expectedSent) {
			return nil, errors.New("This share has changed. Refresh and try again")
		}
		key, expected = record.Key, record.ETag
	}
	download := record
	if err := download.unlock(); err != nil {
		return nil, err
	}
	input := &s3.GetObjectInput{Bucket: &s.bucket, Key: &key}
	if expected != "" {
		input.IfMatch = &expected
	}
	out, err := s.client.GetObject(ctx, input, monitor(tracker))
	if err != nil {
		if expected != "" && statusCode(err) == 412 {
			return nil, errors.New("This share has changed. Refresh and try again")
		}
		return nil, err
	}
	if !legacy {
		// Identical bytes can have the same ETag even after a rename.
		d, metaErr := descriptor(out.Metadata)
		sent, timeErr := time.Parse(time.RFC3339Nano, out.Metadata["sent-at"])
		if record.Format == 0 {
			record.Format = 1
		}
		if metaErr != nil || timeErr != nil || !sent.Equal(record.Sent) || d != record.Descriptor || out.Metadata["kind"] != record.Kind {
			out.Body.Close()
			return nil, errors.New("Share metadata changed. Refresh or run air-share reindex")
		}
	}
	return &Download{ReadCloser: out.Body, Descriptor: download.Descriptor}, nil
}

func isMissing(err error) bool {
	return statusCode(err) == 404
}

// Only remove a companion belonging to the previous per-device JSON layout.
func (s *Store) removeSender(ctx context.Context, r Record) error {
	key := r.Key + senderSuffix
	h, err := s.client.HeadObject(ctx, &s3.HeadObjectInput{Bucket: &s.bucket, Key: &key})
	if isMissing(err) {
		return nil
	}
	if err != nil {
		return err
	}
	if h.Metadata["share-device"] != r.ID {
		return errors.New("The JSON file does not belong to this device")
	}
	sent, err := time.Parse(time.RFC3339Nano, h.Metadata["sent-at"])
	if err != nil || sent.After(r.Sent) || aws.ToString(h.ETag) == "" {
		return errors.New("Device record changed. Refresh and try again")
	}
	_, err = s.client.DeleteObject(ctx, &s3.DeleteObjectInput{Bucket: &s.bucket, Key: &key, IfMatch: h.ETag})
	return err
}

func (s *Store) Delete(ctx context.Context, id, expected, expectedSent string) error {
	if !validID(id) {
		return errors.New("Enter the full 32-character device ID")
	}
	idx, err := s.readIndex(ctx)
	if err != nil {
		return err
	}
	record, ok := idx.Devices[id]
	if !ok {
		return errors.New("Content unavailable")
	}
	if !record.matchesSelection(expected, expectedSent) {
		return errors.New("This share has changed. Refresh and try again")
	}
	if record.LegacySidecar {
		if err = s.removeSender(ctx, record); err != nil {
			return fmt.Errorf("Cannot remove legacy device record: %w", err)
		}
	}
	// A replacement with identical bytes can precede its index update and reuse the ETag.
	current, err := s.lookup(ctx, id)
	if err != nil && !isMissing(err) {
		return err
	}
	if err == nil {
		if current.ETag != record.ETag || !current.Sent.Equal(record.Sent) {
			return errors.New("This share has changed. Refresh and try again")
		}
		_, err = s.client.DeleteObject(ctx, &s3.DeleteObjectInput{Bucket: &s.bucket, Key: &record.Key, IfMatch: &record.ETag})
		if err != nil && !isMissing(err) {
			return err
		}
	}
	err = s.updateIndex(ctx, idx, func(latest *deviceIndex) error {
		if r, ok := latest.Devices[id]; ok && r.ETag == record.ETag && r.Sent.Equal(record.Sent) {
			delete(latest.Devices, id)
		}
		return nil
	})
	if err != nil {
		return fmt.Errorf("Content deleted but devices.json was not updated. Run air-share reindex: %w", err)
	}
	return nil
}

func monitor(t *progress.Tracker) func(*s3.Options) {
	return func(opts *s3.Options) {
		opts.HTTPClient = t.Wrap(opts.HTTPClient)
	}
}
