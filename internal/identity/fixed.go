//go:build local

package identity

import "context"

// fixedProvider returns the super-admin scope for superlocal dev only.
type fixedProvider struct{}

func New() Provider { return fixedProvider{} }

func NewWithMode(mode string) (Provider, error) { return fixedProvider{}, nil }

func (fixedProvider) Mode() string { return "fixed-local" }

func (fixedProvider) Resolve(_ context.Context, meta RequestMeta) (Scope, error) {
	return Scope{
		ProjectID:   firstNonEmpty(meta.ProjectID, "superlocal"),
		Environment: firstNonEmpty(meta.Environment, "dev"),
		ReleaseID:   firstNonEmpty(meta.ReleaseID, "draft"),
		RequestID:   meta.RequestID,
		UserID:      "super-admin",
	}, nil
}

func firstNonEmpty(v, fallback string) string {
	if v != "" {
		return v
	}
	return fallback
}

// NewFixed is available in the local build.
func NewFixed() (Provider, error) { return fixedProvider{}, nil }
