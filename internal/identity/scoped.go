//go:build !local

package identity

import (
	"context"
	"errors"
)

// ErrFixedUnavailable is returned when fixed identity is requested in a
// default (non-local) build. The supervisor must refuse to start.
var ErrFixedUnavailable = errors.New("fixed identity unavailable in this build")

// scopedProvider resolves scope strictly from host config.
type scopedProvider struct{}

func New() Provider { return scopedProvider{} }

// NewWithMode fails closed: identity_mode:fixed is refused here.
func NewWithMode(mode string) (Provider, error) {
	if mode == "fixed" {
		return nil, ErrFixedUnavailable
	}
	return scopedProvider{}, nil
}

func (scopedProvider) Mode() string { return "scoped" }

func (scopedProvider) Resolve(_ context.Context, meta RequestMeta) (Scope, error) {
	if meta.ProjectID == "" || meta.Environment == "" || meta.UserID == "" {
		return Scope{}, errors.New("scoped identity rejects empty scope")
	}
	return Scope{
		ProjectID:   meta.ProjectID,
		Environment: meta.Environment,
		ReleaseID:   meta.ReleaseID,
		RequestID:   meta.RequestID,
		UserID:      meta.UserID,
	}, nil
}

// NewFixed always fails in the default build.
func NewFixed() (Provider, error) { return nil, ErrFixedUnavailable }
