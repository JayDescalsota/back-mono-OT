package gcs

import "testing"

func TestPublicURLRoundTrip(t *testing.T) {
	bucket := "clinic-avatars-123"
	obj := "avatar-00000000-0000-0000-0000-000000000002.jpg"
	u := PublicURL(bucket, obj)
	got, ok := ObjectFromURL(bucket, u)
	if !ok || got != obj {
		t.Fatalf("round trip: got %q ok=%v, want %q", got, ok, obj)
	}
}

func TestObjectFromURLRejectsForeign(t *testing.T) {
	bucket := "clinic-avatars-123"
	for _, u := range []string{
		"https://storage.googleapis.com/other-bucket/a.jpg",
		"https://drive.google.com/uc?export=view&id=abc",
		"data:image/jpeg;base64,abc",
		"https://example.com/a.jpg",
		"https://storage.googleapis.com/" + bucket, // no object
		"",
	} {
		if _, ok := ObjectFromURL(bucket, u); ok {
			t.Fatalf("expected %q to be rejected", u)
		}
	}
}
