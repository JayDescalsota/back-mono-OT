package service

import (
	"context"
	"encoding/base64"
	"fmt"
	"strings"
)

// AvatarUploader persists an avatar image and returns a URL the client can
// load. The production implementation uploads to Google Cloud Storage
// (shared/gcs). A nil uploader means storage is unavailable and photo saves
// fail loud — photos are never stored inline in the database.
type AvatarUploader interface {
	UploadAvatar(ctx context.Context, data []byte, name string) (string, error)
	Delete(ctx context.Context, rawURL string) error
}

const dataURLPrefix = "data:image/"

// isDataURL reports whether s is an inline base64 image (the format the
// frontend produces after downscaling).
func isDataURL(s string) bool { return strings.HasPrefix(s, dataURLPrefix) }

// decodeDataURL extracts the raw bytes from a data:image/...;base64,... value.
func decodeDataURL(s string) ([]byte, error) {
	comma := strings.IndexByte(s, ',')
	if comma < 0 {
		return nil, fmt.Errorf("malformed data url")
	}
	return base64.StdEncoding.DecodeString(s[comma+1:])
}
