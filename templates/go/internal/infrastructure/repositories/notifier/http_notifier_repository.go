// Package notifier implements ports.Notifier (ring 3) over HTTPNotifierProvider. Maps the
// transport response to the named NotificationResult (CA-11) — no bare bool crosses the port.
package notifier

import (
	"context"
	"fmt"

	provnotifier "example.com/app/internal/infrastructure/providers/notifier"
	"example.com/app/internal/usecases/ports"
)

// HTTPNotifierRepository implements ports.Notifier.
type HTTPNotifierRepository struct {
	provider *provnotifier.HTTPNotifierProvider
}

// NewHTTPNotifierRepository is the constructor (CA-05): takes the provider, constructs nothing.
func NewHTTPNotifierRepository(provider *provnotifier.HTTPNotifierProvider) *HTTPNotifierRepository {
	return &HTTPNotifierRepository{provider: provider}
}

func (r *HTTPNotifierRepository) Notify(ctx context.Context, greeting ports.StoredGreeting) (ports.NotificationResult, error) {
	resp, err := r.provider.PostNotification(ctx, map[string]any{"id": greeting.ID, "message": greeting.Message})
	if err != nil {
		return ports.NotificationResult{}, err
	}
	defer resp.Body.Close()
	return ports.NotificationResult{
		Delivered: resp.StatusCode < 300,
		Detail:    fmt.Sprintf("status=%d", resp.StatusCode),
	}, nil
}
