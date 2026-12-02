// Package log emits structured diagnostic events (docs/02 §6).
// Logging is best-effort and non-recursive; errors are swallowed.
package log

import (
	"context"

	"github.com/krismeister/gongsho-v2/sdk/go/abi"
)

func emit(ctx context.Context, level, msg string, fields map[string]any) {
	if fields == nil {
		fields = map[string]any{}
	}
	_, _ = abi.Call(ctx, "log.write", map[string]any{
		"level": level, "message": msg, "fields": fields,
	})
}

// Info emits a diagnostic event.
func Info(ctx context.Context, msg string, fields map[string]any) { emit(ctx, "info", msg, fields) }

// Warn emits a warning event.
func Warn(ctx context.Context, msg string, fields map[string]any) { emit(ctx, "warn", msg, fields) }

// Error emits an error event.
func Error(ctx context.Context, msg string, fields map[string]any) { emit(ctx, "error", msg, fields) }
