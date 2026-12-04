package security

import (
	"net/http"
	"testing"
)

func TestValidateToken(t *testing.T) {
	t.Run("auth disabled accepts anything", func(t *testing.T) {
		if !ValidateToken("", "") || !ValidateToken("", "whatever") {
			t.Fatal("empty configured token must accept every request")
		}
	})
	t.Run("correct token accepted", func(t *testing.T) {
		if !ValidateToken("s3cret", "s3cret") {
			t.Fatal("correct token must be accepted")
		}
	})
	t.Run("wrong token rejected", func(t *testing.T) {
		for _, supplied := range []string{"", "wrong", "s3cre", "s3cret-longer", "S3CRET"} {
			if ValidateToken("s3cret", supplied) {
				t.Fatalf("token %q must be rejected", supplied)
			}
		}
	})
}

func TestBearerToken(t *testing.T) {
	r, _ := http.NewRequest(http.MethodGet, "/", nil)
	if got := BearerToken(r); got != "" {
		t.Fatalf("missing header: got %q, want empty", got)
	}
	r.Header.Set("Authorization", "Bearer abc-123")
	if got := BearerToken(r); got != "abc-123" {
		t.Fatalf("got %q, want %q", got, "abc-123")
	}
	r.Header.Set("Authorization", "Basic abc-123")
	if got := BearerToken(r); got != "" {
		t.Fatalf("non-bearer scheme: got %q, want empty", got)
	}
}
