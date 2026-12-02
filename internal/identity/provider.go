// Package identity resolves the trusted execution scope.
// Build-selected via -tags local (docs/02 §6): never guest-requestable.
package identity

import "context"

// Scope is the trusted execution scope injected by the host.
type Scope struct {
	ProjectID   string
	Environment string
	ReleaseID   string
	RequestID   string
	UserID      string
}

// RequestMeta is the host-known metadata for one invocation.
type RequestMeta struct {
	ProjectID   string
	Environment string
	ReleaseID   string
	RequestID   string
	UserID      string
}

// Provider resolves scopes for invocations.
type Provider interface {
	Resolve(ctx context.Context, meta RequestMeta) (Scope, error)
	Mode() string
}
