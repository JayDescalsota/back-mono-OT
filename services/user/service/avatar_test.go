package service_test

import (
	"context"
	"encoding/base64"
	"testing"

	"github.com/clinicmanager/services/user/graph/model"
	"github.com/clinicmanager/services/user/models"
	"github.com/clinicmanager/services/user/service"
)

func profileInput(first string, avatar *string) model.UserProfileInput {
	in := model.UserProfileInput{FirstName: first}
	in.Avatar = avatar
	return in
}

// fakeAvatars records uploads/deletions so tests can assert the storage branch.
type fakeAvatars struct {
	uploaded map[string][]byte
	url      string
	deleted  []string
	fail     bool
}

func newFakeAvatars() *fakeAvatars {
	return &fakeAvatars{uploaded: map[string][]byte{}, url: "https://drive.google.com/uc?export=view&id=file-123"}
}

func (f *fakeAvatars) UploadAvatar(ctx context.Context, data []byte, name string) (string, error) {
	if f.fail {
		return "", context.DeadlineExceeded
	}
	f.uploaded[name] = data
	return f.url, nil
}

func (f *fakeAvatars) Delete(ctx context.Context, rawURL string) error {
	f.deleted = append(f.deleted, rawURL)
	return nil
}

const testDataURL = "data:image/jpeg;base64,/9j/4AAQSkZJRg==" // a few JPEG header bytes

var wantAvatarBytes = func() int {
	b, _ := base64.StdEncoding.DecodeString("/9j/4AAQSkZJRg==")
	return len(b)
}()

func profileWithAvatar(url string) *models.UserProfile {
	return &models.UserProfile{UserID: "u1", FirstName: "Jane", Avatar: &url}
}

func TestUpsertProfileUploadsDataURLToStorage(t *testing.T) {
	av := newFakeAvatars()
	svc := service.NewUserService(defaultMock(), currentUser("u1"), nil, av)

	avatar := testDataURL
	out, err := svc.UpsertProfile(context.Background(), "u1", profileInput("Jane", &avatar))
	if err != nil {
		t.Fatalf("UpsertProfile: %v", err)
	}
	if out.Avatar == nil || *out.Avatar != av.url {
		t.Fatalf("expected drive URL stored, got %v", out.Avatar)
	}
	if len(av.uploaded["avatar-u1.jpg"]) != wantAvatarBytes {
		t.Fatalf("uploaded %d bytes, want %d", len(av.uploaded["avatar-u1.jpg"]), wantAvatarBytes)
	}
}

func TestUpsertProfileFailsLoudWhenNoStorage(t *testing.T) {
	svc := service.NewUserService(defaultMock(), currentUser("u1"), nil, nil)

	avatar := testDataURL
	_, err := svc.UpsertProfile(context.Background(), "u1", profileInput("Jane", &avatar))
	if err == nil {
		t.Fatal("expected photo save to fail without object storage")
	}
}

func TestUpsertProfileClearsAvatarOnEmptyString(t *testing.T) {
	av := newFakeAvatars()
	svc := service.NewUserService(defaultMock(), currentUser("u1"), nil, av)

	empty := ""
	out, err := svc.UpsertProfile(context.Background(), "u1", profileInput("Jane", &empty))
	if err != nil {
		t.Fatalf("UpsertProfile: %v", err)
	}
	if out.Avatar == nil || *out.Avatar != "" {
		t.Fatalf("expected empty avatar, got %v", out.Avatar)
	}
	if len(av.uploaded) != 0 {
		t.Fatalf("no upload expected for a clear, got %v", av.uploaded)
	}
}

func TestUpsertProfileReplacesOldDrivePhoto(t *testing.T) {
	av := newFakeAvatars()
	mock := defaultMock()
	oldURL := "https://drive.google.com/uc?export=view&id=old-file"
	mock.profile = profileWithAvatar(oldURL)
	svc := service.NewUserService(mock, currentUser("u1"), nil, av)

	avatar := testDataURL
	if _, err := svc.UpsertProfile(context.Background(), "u1", profileInput("Jane", &avatar)); err != nil {
		t.Fatalf("UpsertProfile: %v", err)
	}
	if len(av.deleted) != 1 || av.deleted[0] != oldURL {
		t.Fatalf("expected old photo deleted, got %v", av.deleted)
	}
}

func TestUpsertProfileOmittedAvatarPreservesExisting(t *testing.T) {
	av := newFakeAvatars()
	mock := defaultMock()
	oldURL := "https://drive.google.com/uc?export=view&id=keep-me"
	mock.profile = profileWithAvatar(oldURL)
	svc := service.NewUserService(mock, currentUser("u1"), nil, av)

	out, err := svc.UpsertProfile(context.Background(), "u1", profileInput("Jane", nil))
	if err != nil {
		t.Fatalf("UpsertProfile: %v", err)
	}
	if out.Avatar == nil || *out.Avatar != oldURL {
		t.Fatalf("expected existing avatar preserved, got %v", out.Avatar)
	}
	if len(av.uploaded) != 0 || len(av.deleted) != 0 {
		t.Fatalf("no storage calls expected, got uploads=%v deletes=%v", av.uploaded, av.deleted)
	}
}

func TestUpsertProfileFailsLoudOnUploadError(t *testing.T) {
	av := newFakeAvatars()
	av.fail = true
	svc := service.NewUserService(defaultMock(), currentUser("u1"), nil, av)

	avatar := testDataURL
	if _, err := svc.UpsertProfile(context.Background(), "u1", profileInput("Jane", &avatar)); err == nil {
		t.Fatal("expected upload failure to surface")
	}
}
