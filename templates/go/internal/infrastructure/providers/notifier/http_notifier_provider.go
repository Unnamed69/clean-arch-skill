// Package notifier provides HTTPNotifierProvider (ring 3): owns an *http.Client and is the sole
// reader of NotifierURL (CA-07, CA-08). Only constructed when Settings.NotificationsEnabled is
// true — see bootstrap's wiring — so the default template boots and runs its gate with no live
// service and no network access at all.
package notifier

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"time"

	"example.com/app/internal/infrastructure"
)

// HTTPNotifierProvider implements the lifecycle pair; client is built in Open so construction
// itself never dials anything (CA-15's wiring/starting split applies to providers too).
type HTTPNotifierProvider struct {
	baseURL string
	client  *http.Client
}

// NewHTTPNotifierProvider is the constructor (CA-05): takes settings, constructs no collaborator.
func NewHTTPNotifierProvider(settings infrastructure.Settings) *HTTPNotifierProvider {
	return &HTTPNotifierProvider{baseURL: settings.NotifierURL}
}

func (p *HTTPNotifierProvider) Open(_ context.Context) error {
	p.client = &http.Client{Timeout: 5 * time.Second}
	return nil
}

func (p *HTTPNotifierProvider) Close(_ context.Context) error {
	p.client = nil
	return nil
}

// PostNotification is an adapter method facing the third-party surface (infrastructure/ is
// exempt from CA-13's no-nullable-collaborator rule — an adapter's own injectable seam).
func (p *HTTPNotifierProvider) PostNotification(ctx context.Context, payload map[string]any) (*http.Response, error) {
	body, err := json.Marshal(payload)
	if err != nil {
		return nil, err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, p.baseURL+"/notifications", bytes.NewReader(body))
	if err != nil {
		return nil, err
	}
	req.Header.Set("Content-Type", "application/json")
	return p.client.Do(req)
}
