package service

import (
	"context"
	"strings"
	"testing"

	"github.com/google/uuid"
)

func TestDeleteBranchServiceRequiresReason(t *testing.T) {
	service := &PaymentService{
		ServiceManagementAuthorization: func(context.Context, string) error { return nil },
	}

	err := service.DeleteBranchService(
		context.Background(),
		uuid.NewString(),
		uuid.NewString(),
		uuid.NewString(),
		" \n ",
		uuid.NewString(),
	)
	if err == nil || !strings.Contains(err.Error(), "reason is required") {
		t.Fatalf("DeleteBranchService() error = %v, want required-reason error", err)
	}
}

func TestServiceManagementWritesFailClosedWithoutAuthorization(t *testing.T) {
	service := &PaymentService{}

	_, err := service.SetBranchService(
		context.Background(),
		uuid.NewString(),
		uuid.NewString(),
		uuid.NewString(),
		nil,
		0,
		true,
	)
	if err == nil || !strings.Contains(err.Error(), "authorization is not configured") {
		t.Fatalf("SetBranchService() error = %v, want missing-authorization error", err)
	}
}
