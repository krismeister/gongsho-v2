//go:build !local

package conformance

import (
	"context"
	"testing"

	"github.com/krismeister/gongsho-v2/internal/identity"
)

func TestIdentityDefaultScoped(t *testing.T) {
	p := identity.New()
	if p.Mode() != "scoped" {
		t.Fatalf("mode=%s, want scoped", p.Mode())
	}
	if _, err := identity.NewFixed(); err == nil {
		t.Fatal("NewFixed unexpectedly available in default build")
	} else if err != identity.ErrFixedUnavailable && err.Error() != "fixed identity unavailable in this build" {
		t.Fatalf("wrong error: %v", err)
	}
	if _, err := identity.NewWithMode("fixed"); err == nil {
		t.Fatal("identity_mode:fixed unexpectedly accepted in default build")
	}
	s, err := p.Resolve(context.Background(), identity.RequestMeta{
		ProjectID: "p", Environment: "e", UserID: "u", RequestID: "r",
	})
	if err != nil {
		t.Fatal(err)
	}
	if s.UserID != "u" || s.ProjectID != "p" {
		t.Fatalf("scoped resolve mismatch: %+v", s)
	}
	if _, err := p.Resolve(context.Background(), identity.RequestMeta{}); err == nil {
		t.Fatal("empty scope unexpectedly accepted")
	}
}
