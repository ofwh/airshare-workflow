package storage

import (
	"errors"
	"net/url"
	"os"
	"strings"
	"unicode/utf8"

	"github.com/aws/aws-sdk-go-v2/aws"
	"github.com/aws/aws-sdk-go-v2/credentials"
	"github.com/aws/aws-sdk-go-v2/service/s3"
)

type Store struct {
	client      *s3.Client
	bucket, key string
}

func sharedFolder(key string) (string, error) {
	key = strings.Trim(key, "/")
	if len(key)+len("/devices/")+32+len(senderSuffix) > 1024 || !utf8.ValidString(key) {
		return "", errors.New("Invalid or excessively long shared folder")
	}
	for _, part := range strings.Split(key, "/") {
		if part == "." || part == ".." {
			return "", errors.New("Remove . and .. segments from the shared folder")
		}
	}
	return key, nil
}

func setting(name string) string {
	return strings.TrimSpace(os.Getenv(name))
}

func endpointURL(value string) (string, error) {
	if value == "" {
		return "", nil
	}
	// HTTP requires an explicit scheme.
	switch {
	case strings.HasPrefix(value, "//"):
		value = "https:" + value
	case !strings.Contains(value, "://"):
		value = "https://" + value
	}
	u, err := url.Parse(value)
	if err != nil || u.Hostname() == "" || u.User != nil || strings.ContainsAny(value, "?#") || (u.Scheme != "https" && u.Scheme != "http") {
		return "", errors.New("Enter an endpoint such as s3.example.org or https://s3.example.org")
	}
	return strings.TrimRight(u.String(), "/"), nil
}

func New() (*Store, error) {
	bucket, region := setting("S3_BUCKET"), setting("S3_REGION")
	id, secret := setting("S3_ACCESS_KEY"), setting("S3_SECRET_KEY")
	if bucket == "" || id == "" || secret == "" {
		return nil, errors.New("Enter your bucket, access ID and secret key")
	}
	if region == "" {
		region = "us-east-1"
	}
	endpoint, err := endpointURL(setting("S3_ENDPOINT"))
	if err != nil {
		return nil, err
	}
	key, err := sharedFolder(setting("S3_KEY"))
	if err != nil {
		return nil, err
	}
	opts := s3.Options{
		Region:                     region,
		Credentials:                credentials.NewStaticCredentialsProvider(id, secret, setting("S3_SESSION_TOKEN")),
		RequestChecksumCalculation: aws.RequestChecksumCalculationWhenRequired,
	}
	switch setting("S3_PATH_STYLE") {
	case "", "auto":
		opts.UsePathStyle = endpoint != ""
	case "1":
		opts.UsePathStyle = true
	case "0":
		opts.UsePathStyle = false
	default:
		return nil, errors.New("S3_PATH_STYLE must be auto, 1 or 0")
	}
	if endpoint != "" {
		opts.BaseEndpoint = aws.String(endpoint)
	}
	return &Store{s3.New(opts), bucket, key}, nil
}
