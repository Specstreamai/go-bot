package controller

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/url"
)

const settingsPath = "/v1/settings/models"

func (m *Manager) requestHost(ctx context.Context, record Account, method, path string, input, output any) (int, error) {
	target, err := url.Parse(record.HostEndpoint)
	if err != nil || target.Scheme != "http" || target.Host == "" {
		return 0, errHostUnavailable
	}
	var body io.Reader
	if input != nil {
		data, err := json.Marshal(input)
		if err != nil {
			return 0, err
		}
		body = bytes.NewReader(data)
	}
	req, err := http.NewRequestWithContext(ctx, method, record.HostEndpoint+path, body)
	if err != nil {
		return 0, err
	}
	req.Header.Set("Authorization", "Bearer "+record.HostToken)
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	res, err := m.Client.Do(req)
	if err != nil {
		return 0, err
	}
	defer res.Body.Close()
	if output != nil && res.StatusCode >= 200 && res.StatusCode < 300 {
		err = decodeJSON(io.LimitReader(res.Body, 1<<20), output)
	}
	return res.StatusCode, err
}
