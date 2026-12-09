package appinfo

import (
	"encoding/json"
	"os"
	"testing"
)

func TestAppInfoMatchesTanJSON(t *testing.T) {
	data, err := os.ReadFile("../../../tan.json")
	if err != nil {
		t.Fatal(err)
	}
	var cfg struct {
		Name    string `json:"name"`
		ID      string `json:"id"`
		Version string `json:"version"`
	}
	if err := json.Unmarshal(data, &cfg); err != nil {
		t.Fatal(err)
	}
	if cfg.Name != Name || cfg.ID != ID || cfg.Version != Version {
		t.Errorf("tan.json = %+v, appinfo = %s / %s / %s", cfg, Name, ID, Version)
	}
}
