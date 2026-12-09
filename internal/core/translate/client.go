package translate

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"time"
)

var ErrUnconfigured = errors.New("translation service is not configured")

type Client struct {
	Endpoint, APIKey string
	HTTP             *http.Client
}

func Endpoint(value string) (string, error) {
	value = strings.TrimSpace(value)
	if value == "" {
		return "", ErrUnconfigured
	}
	u, err := url.Parse(value)
	if err != nil || u.Hostname() == "" || u.User != nil || u.RawQuery != "" || u.Fragment != "" ||
		(u.Scheme != "https" && u.Scheme != "http") {
		return "", errors.New("invalid translation service address")
	}
	u.Path = strings.TrimRight(u.Path, "/")
	if !strings.HasSuffix(u.Path, "/translate") {
		u.Path += "/translate"
	}
	return u.String(), nil
}

func (c Client) Translate(ctx context.Context, text, target string) (string, error) {
	endpoint, err := Endpoint(c.Endpoint)
	if err != nil {
		return "", err
	}
	if len(text) > 4<<20 || strings.TrimSpace(text) == "" || target == "" {
		return "", errors.New("invalid translation request")
	}
	request, err := json.Marshal(map[string]string{
		"q": text, "source": "auto", "target": target, "format": "text", "api_key": c.APIKey,
	})
	if err != nil {
		return "", err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, endpoint, bytes.NewReader(request))
	if err != nil {
		return "", err
	}
	req.Header.Set("Content-Type", "application/json")
	client := &http.Client{Timeout: 45 * time.Second}
	if c.HTTP != nil {
		copy := *c.HTTP
		client = &copy
	}
	client.CheckRedirect = func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }
	response, err := client.Do(req)
	if err != nil {
		return "", err
	}
	defer response.Body.Close()
	if response.StatusCode < 200 || response.StatusCode >= 300 {
		return "", fmt.Errorf("translation service returned HTTP %d", response.StatusCode)
	}
	var payload struct{ TranslatedText string }
	if err := json.NewDecoder(io.LimitReader(response.Body, 12<<20)).Decode(&payload); err != nil {
		return "", err
	}
	return payload.TranslatedText, nil
}
