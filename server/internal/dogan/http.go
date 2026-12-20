// SPDX-FileCopyrightText: 2026 lasse tech, Lars Gossard
// SPDX-License-Identifier: AGPL-3.0-or-later

package dogan

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
)

// apiError is an error code Dogan answered with.
type apiError struct {
	status int
	code   string
}

func (e *apiError) Error() string { return fmt.Sprintf("dogan: %d %s", e.status, e.code) }

// permanent reports a 4xx other than 429.
func (e *apiError) permanent() bool {
	return e.status >= 400 && e.status < 500 && e.status != http.StatusTooManyRequests
}

func isCode(err error, code string) bool {
	var apiErr *apiError
	return errors.As(err, &apiErr) && apiErr.code == code
}

func (c *Client) post(ctx context.Context, path string, body []byte, header map[string]string, out any) error {
	return c.postTo(ctx, c.cfg.URL, path, body, header, out)
}

func (c *Client) postTo(ctx context.Context, base, path string, body []byte, header map[string]string, out any) error {
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, base+path, bytes.NewReader(body))
	if err != nil {
		return fmt.Errorf("dogan request: %w", err)
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("User-Agent", "palaverd/"+c.cfg.Version)
	for k, v := range header {
		req.Header.Set(k, v)
	}
	resp, err := c.http.Do(req)
	if err != nil {
		return fmt.Errorf("dogan request: %w", err)
	}
	defer func() { _ = resp.Body.Close() }()
	data, err := io.ReadAll(io.LimitReader(resp.Body, 64<<10))
	if err != nil {
		return fmt.Errorf("dogan response: %w", err)
	}
	if resp.StatusCode != http.StatusOK {
		var e struct {
			Error string `json:"error"`
		}
		_ = json.Unmarshal(data, &e)
		return &apiError{status: resp.StatusCode, code: e.Error}
	}
	if err := json.Unmarshal(data, out); err != nil {
		return fmt.Errorf("dogan response: %w", err)
	}
	return nil
}
