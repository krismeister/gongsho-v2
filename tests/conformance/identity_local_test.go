//go:build local

package conformance

import (
	"context"
	"testing"

	"github.com/krismeister/gongsho-v2/internal/identity"
)

func TestIdentityLocalFixed(t *testing.T) {
	p := identity.New()
	if p.Mode() != "fixed-local" {
		t.Fatalf("mode=%s, want fixed-local", p.Mode())
	}
	s, err := p.Resolve(context.Background(), identity.RequestMeta{ProjectID: "p", RequestID: "r"})
	if err != nil {
		t.Fatal(err)
	}
	if s.UserID != "super-admin" {
		t.Fatalf("user=%s, want super-admin", s.UserID)
	}
	if _, err := identity.NewFixed(); err != nil {
		t.Fatalf("NewFixed failed in local build: %v", err)
	}
}
