package storage

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"math/rand/v2"
	"sort"
	"strings"
	"time"

	"github.com/aws/aws-sdk-go-v2/aws"
	"github.com/aws/aws-sdk-go-v2/service/s3"
)

const maxIndexBytes = 8 << 20

type deviceIndex struct {
	Version int               `json:"version"`
	Devices map[string]Record `json:"devices"`
	etag    string
}

func (s *Store) indexKey() string {
	return strings.TrimSuffix(s.prefix(), "/") + ".json"
}

func statusCode(err error) int {
	var status interface{ HTTPStatusCode() int }
	if errors.As(err, &status) {
		return status.HTTPStatusCode()
	}
	return 0
}

func (s *Store) readIndex(ctx context.Context) (*deviceIndex, error) {
	out, err := s.client.GetObject(ctx, &s3.GetObjectInput{Bucket: &s.bucket, Key: aws.String(s.indexKey())})
	if err != nil {
		if isMissing(err) {
			// Discover shares from releases that predate the shared index.
			return s.scan(ctx)
		}
		return nil, err
	}
	defer out.Body.Close()
	data, err := io.ReadAll(io.LimitReader(out.Body, maxIndexBytes+1))
	if err != nil {
		return nil, err
	}
	if len(data) > maxIndexBytes {
		return nil, errors.New("devices.json exceeds the 8 MiB limit")
	}
	var idx deviceIndex
	if err = json.Unmarshal(data, &idx); err != nil {
		return nil, fmt.Errorf("Cannot read devices.json: %w", err)
	}
	idx.etag = aws.ToString(out.ETag)
	if (idx.Version != 1 && idx.Version != 2) || idx.Devices == nil || idx.etag == "" {
		return nil, errors.New("Invalid or unsupported devices.json")
	}
	for id, r := range idx.Devices {
		if !r.Descriptor.Valid(r.Kind) || !validID(id) || r.ID != id || r.Key != s.prefix()+id || !validLabel(r.Name) || r.ETag == "" || r.Sent.IsZero() || r.Updated.IsZero() || (r.Encryption == "age" && (r.Sealed == "" || r.Preview != "")) {
			return nil, fmt.Errorf("Invalid device entry in devices.json: %q", id)
		}
	}
	return &idx, nil
}

func (s *Store) writeIndex(ctx context.Context, idx *deviceIndex) error {
	idx.Version = 2
	data, err := json.MarshalIndent(idx, "", "  ")
	if err != nil {
		return err
	}
	if len(data) > maxIndexBytes {
		return errors.New("devices.json exceeds the 8 MiB limit")
	}
	input := &s3.PutObjectInput{
		Bucket: &s.bucket, Key: aws.String(s.indexKey()), Body: bytes.NewReader(data),
		ContentType: aws.String("application/json; charset=utf-8"), CacheControl: aws.String("no-store"),
	}
	if idx.etag == "" {
		input.IfNoneMatch = aws.String("*")
	} else {
		input.IfMatch = &idx.etag
	}
	_, err = s.client.PutObject(ctx, input)
	return err
}

// Reapply the change to the latest snapshot after competing writes. Never
// replace an index unconditionally, including during first-time migration.
func (s *Store) updateIndex(ctx context.Context, idx *deviceIndex, change func(*deviceIndex) error) error {
	var err error
	for attempt := 0; attempt < 6; attempt++ {
		if attempt > 0 {
			delay := time.Duration(25<<attempt) * time.Millisecond
			select {
			case <-ctx.Done():
				return ctx.Err()
			case <-time.After(delay/2 + rand.N(delay/2)):
			}
			idx, err = s.readIndex(ctx)
			if err != nil {
				return err
			}
		}
		if err = change(idx); err != nil {
			return err
		}
		err = s.writeIndex(ctx, idx)
		if code := statusCode(err); code != 409 && code != 412 {
			return err
		}
	}
	return errors.New("devices.json is busy. Retry or run air-share reindex")
}

// Decrypt copies only. Index updates must never write decrypted metadata.
func (s *Store) List(ctx context.Context) ([]Record, error) {
	records, err := s.records(ctx)
	for i := range records {
		if records[i].unlock() != nil {
			records[i].Kind = "locked"
		}
		records[i].Sealed = ""
	}
	return records, err
}

func (s *Store) records(ctx context.Context) ([]Record, error) {
	idx, err := s.readIndex(ctx)
	if err != nil {
		return nil, err
	}
	records := make([]Record, 0, len(idx.Devices))
	for _, r := range idx.Devices {
		records = append(records, r)
	}
	sort.Slice(records, func(i, j int) bool {
		a, b := records[i], records[j]
		if !a.Updated.Equal(b.Updated) {
			return a.Updated.After(b.Updated)
		}
		if !a.Sent.Equal(b.Sent) {
			return a.Sent.After(b.Sent)
		}
		return a.ID < b.ID
	})
	return records, nil
}

func (s *Store) Reindex(ctx context.Context) error {
	idx, err := s.readIndex(ctx)
	if err != nil {
		return err
	}
	return s.updateIndex(ctx, idx, func(idx *deviceIndex) error {
		if idx.etag == "" {
			return nil
		}
		fresh, err := s.scan(ctx)
		if err != nil {
			return err
		}
		for id, r := range fresh.Devices {
			if old, ok := idx.Devices[id]; ok && old.ETag == r.ETag && old.Sent.Equal(r.Sent) {
				r.Preview = old.Preview
				fresh.Devices[id] = r
			}
		}
		idx.Devices = fresh.Devices
		return nil
	})
}
