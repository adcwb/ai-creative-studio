package netguard

import (
	"errors"
	"testing"
)

func TestValidateOutboundEndpoint(t *testing.T) {
	allowed := []string{
		"http://127.0.0.1:8188/system_stats",
		"http://10.0.0.12:8080/v1",
		"https://api.example.com/v1/models",
	}
	for _, u := range allowed {
		if err := ValidateOutboundEndpoint(u); err != nil {
			t.Fatalf("expected %s to be allowed, got %v", u, err)
		}
	}

	blocked := []string{
		"http://169.254.169.254/latest/meta-data/",
		"http://100.100.100.200/latest/meta-data/",
		"http://metadata.google.internal/computeMetadata/v1/",
		"http://[fe80::1]/",
	}
	for _, u := range blocked {
		if err := ValidateOutboundEndpoint(u); !errors.Is(err, ErrBlockedEndpoint) {
			t.Fatalf("expected ErrBlockedEndpoint for %s, got %v", u, err)
		}
	}
}
