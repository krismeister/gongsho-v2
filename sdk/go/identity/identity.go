// Package identity exposes read-only execution identity (docs/02 §6).
// The host injects scope; guest IDs are never trusted.
package identity

import (
	"context"
	"encoding/json"

	"github.com/krismeister/gongsho-v2/sdk/go/abi"
)

// Identity is the public scope visible to guests (snake_case on wire).
type Identity struct {
	ProjectID   string `json:"project_id"`
	Environment string `json:"environment"`
	ReleaseID   string `json:"release_id"`
	RequestID   string `json:"request_id"`
	UserID      string `json:"user_id"`
}

// Current returns the host-injected scope for this invocation.
func Current(ctx context.Context) (Identity, error) {
	raw, err := abi.Call(ctx, "identity.current", map[string]any{})
	if err != nil {
		return Identity{}, err
	}
	var out Identity
	if err := json.Unmarshal(raw, &out); err != nil {
		return Identity{}, &abi.Error{Code: abi.CodeInternal, Message: "decode identity: " + err.Error()}
	}
	return out, nil
}
