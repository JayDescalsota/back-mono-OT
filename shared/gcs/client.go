// Package gcs uploads avatar images to a Google Cloud Storage bucket using a
// service account and returns a public object URL.
//
// (Drive was the first attempt, but service accounts have no personal-Drive
// storage quota — GCS is Google's real bucket service and works with the same
// service account.)
//
// Photos are small (client-downscaled ~256px JPEGs, ~15 KB), so public
// object URLs on Google's CDN are the storage backend: browsers load them
// directly and the app never proxies image bytes. Object names are
// unguessable (avatar-<userID>.jpg), which keeps the links effectively
// private.
package gcs

import (
	"context"
	"fmt"
	"net/url"
	"os"
	"strings"

	"cloud.google.com/go/storage"
	"golang.org/x/oauth2/google"
	"google.golang.org/api/option"
)

const scope = "https://www.googleapis.com/auth/devstorage.full_control"

// Client wraps the GCS API for the single use case this app needs:
// uploading avatar objects into one bucket.
type Client struct {
	bucket *storage.BucketHandle
	name   string
}

// New loads the service-account JSON key and dials the GCS API.
// saKeyFile is the path to the downloaded key file; bucketName is the name
// of the bucket the service account can write to.
func New(saKeyFile, bucketName string) (*Client, error) {
	key, err := os.ReadFile(saKeyFile)
	if err != nil {
		return nil, fmt.Errorf("read service account key: %w", err)
	}
	creds, err := google.CredentialsFromJSON(context.Background(), key, scope)
	if err != nil {
		return nil, fmt.Errorf("parse service account key: %w", err)
	}
	client, err := storage.NewClient(context.Background(), option.WithCredentials(creds))
	if err != nil {
		return nil, fmt.Errorf("dial gcs api: %w", err)
	}
	return &Client{bucket: client.Bucket(bucketName), name: bucketName}, nil
}

// Upload writes data as an object in the bucket, marks it publicly readable,
// and returns the CDN URL.
func (c *Client) UploadAvatar(ctx context.Context, data []byte, objectName string) (string, error) {
	h := c.bucket.Object(objectName)
	w := h.NewWriter(ctx)
	w.ContentType = "image/jpeg"
	if _, err := w.Write(data); err != nil {
		return "", fmt.Errorf("upload avatar to gcs: %w", err)
	}
	if err := w.Close(); err != nil {
		return "", fmt.Errorf("upload avatar to gcs: %w", err)
	}
	// Per-object public read so the URL works regardless of bucket policy.
	if err := h.ACL().Set(ctx, "allUsers", storage.RoleReader); err != nil {
		return "", fmt.Errorf("make avatar public in gcs: %w", err)
	}
	return PublicURL(c.name, objectName), nil
}

// PublicURL builds the CDN URL for an object in a bucket.
func PublicURL(bucket, object string) string {
	return "https://storage.googleapis.com/" + bucket + "/" + object
}

// ObjectFromURL extracts the object name from a URL produced by PublicURL.
// The boolean result reports whether url pointed at this bucket at all.
func ObjectFromURL(bucket, rawURL string) (string, bool) {
	u, err := url.Parse(rawURL)
	if err != nil || u.Host != "storage.googleapis.com" {
		return "", false
	}
	prefix := "/" + bucket + "/"
	if !strings.HasPrefix(u.Path, prefix) {
		return "", false
	}
	name := strings.TrimPrefix(u.Path, prefix)
	return name, name != ""
}

// Delete removes an object by the URL previously returned from UploadAvatar.
// URLs from other buckets/hosts are ignored. Callers treat errors as
// best-effort.
func (c *Client) Delete(ctx context.Context, rawURL string) error {
	name, ok := ObjectFromURL(c.name, rawURL)
	if !ok {
		return nil
	}
	return c.bucket.Object(name).Delete(ctx)
}
