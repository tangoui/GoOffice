package translate

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"sync/atomic"
	"testing"
)

func TestTranslateUnconfiguredPrompts(t *testing.T) {
	var requests atomic.Int32
	server := httptest.NewServer(http.HandlerFunc(func(http.ResponseWriter, *http.Request) { requests.Add(1) }))
	defer server.Close()
	client := Client{HTTP: server.Client()}
	_, err := client.Translate(context.Background(), "Hello", "ja")
	if !errors.Is(err, ErrUnconfigured) || requests.Load() != 0 {
		t.Fatalf("unconfigured translation = %v, requests %d", err, requests.Load())
	}
}

func TestLibreTranslateRequest(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var query map[string]string
		if r.Method != http.MethodPost || r.URL.Path != "/translate" || json.NewDecoder(r.Body).Decode(&query) != nil ||
			query["api_key"] != "example-key" || query["q"] != "Hello" || query["source"] != "auto" || query["target"] != "ja" {
			t.Errorf("unexpected request: %s %s %+v", r.Method, r.URL.Path, query)
		}
		_, _ = w.Write([]byte("{\"translatedText\":\"こんにちは\"}"))
	}))
	defer server.Close()
	client := Client{Endpoint: server.URL, APIKey: "example-key", HTTP: server.Client()}
	got, err := client.Translate(context.Background(), "Hello", "ja")
	if err != nil || got != "こんにちは" {
		t.Fatalf("Translate = %q, %v", got, err)
	}
}
