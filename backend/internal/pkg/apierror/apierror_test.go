package apierror

import (
	"errors"
	"fmt"
	"net/http"
	"testing"
)

func TestFromKeepsAPIErrorThroughWrapping(t *testing.T) {
	original := NotFound("Ses profili bulunamadı.")
	wrapped := fmt.Errorf("voices: %w", original)

	got := From(wrapped)
	if got != original {
		t.Fatalf("From sarılmış *Error'u bulmalı, got %+v", got)
	}
	if got.Status != http.StatusNotFound || got.Code != CodeNotFound {
		t.Errorf("got %d %s", got.Status, got.Code)
	}
}

func TestFromUnknownErrorBecomesInternal(t *testing.T) {
	cause := errors.New("disk dolu")
	got := From(cause)

	if got.Status != http.StatusInternalServerError || got.Code != CodeInternal {
		t.Errorf("got %d %s", got.Status, got.Code)
	}
	if !errors.Is(got, cause) {
		t.Error("orijinal hata Unwrap ile erişilebilir olmalı")
	}
}

func TestWithDetailsAndWrapDoNotMutateOriginal(t *testing.T) {
	base := New(http.StatusConflict, CodeConflict, "Çakışma.")
	_ = base.WithDetails(map[string]any{"id": "x"})
	_ = base.Wrap(errors.New("neden"))

	if base.Details != nil || base.Err != nil {
		t.Errorf("orijinal değişmemeli: %+v", base)
	}
}

func TestValidation(t *testing.T) {
	err := Validation(map[string]string{"name": "zorunlu"})
	if err.Status != http.StatusUnprocessableEntity || err.Code != CodeValidationFailed {
		t.Errorf("got %d %s", err.Status, err.Code)
	}
	fields, ok := err.Details["fields"].(map[string]any)
	if !ok || fields["name"] != "zorunlu" {
		t.Errorf("details = %v", err.Details)
	}
}
