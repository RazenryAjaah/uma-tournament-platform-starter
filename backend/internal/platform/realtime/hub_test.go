package realtime

import "testing"

func TestComputeAcceptKeyMatchesRFC6455(t *testing.T) {
	// Official RFC 6455 Section 1.3 test vector.
	got := computeAcceptKey("dGhlIHNhbXBsZSBub25jZQ==")
	want := "s3pPLMBiTxaQ9kYGzzhZRbK+xOo="
	if got != want {
		t.Fatalf("expected %q, got %q", want, got)
	}
}
