package main

import (
	"encoding/json"
	"net/url"
	"os"
	"path/filepath"
	"reflect"
	"testing"

	"github.com/tangoui/tango"
)

func TestFileAssociationArgs(t *testing.T) {
	data, err := os.ReadFile("tan.json")
	if err != nil {
		t.Fatal(err)
	}
	var config struct {
		FileAssociations []struct{ Ext, MIME string }
	}
	if err := json.Unmarshal(data, &config); err != nil {
		t.Fatal(err)
	}
	mimeTypes := map[string]string{
		"pdf":   "application/pdf",
		"ofd":   "application/ofd",
		"docx":  "application/vnd.openxmlformats-officedocument.wordprocessingml.document",
		"xlsx":  "application/vnd.openxmlformats-officedocument.spreadsheetml.sheet",
		"pptx":  "application/vnd.openxmlformats-officedocument.presentationml.presentation",
		"csv":   "text/csv",
		"doc":   "application/msword",
		"xls":   "application/vnd.ms-excel",
		"ppt":   "application/vnd.ms-powerpoint",
		"wps":   "application/vnd.kingsoft.wps",
		"et":    "application/vnd.kingsoft.et",
		"dps":   "application/vnd.kingsoft.dps",
		"odt":   "application/vnd.oasis.opendocument.text",
		"ods":   "application/vnd.oasis.opendocument.spreadsheet",
		"odp":   "application/vnd.oasis.opendocument.presentation",
		"rtf":   "application/rtf",
		"txt":   "text/plain",
		"html":  "text/html",
		"htm":   "text/html",
		"gflow": "application/vnd.gooffice.flowchart+json",
		"gmind": "application/vnd.gooffice.mind-map+json",
	}
	if len(config.FileAssociations) != len(mimeTypes) {
		t.Fatalf("registered file types = %v; want %d supported types", config.FileAssociations, len(mimeTypes))
	}
	dir := t.TempDir()
	args := []string{"--ignored-flag"}
	var want []string
	for _, association := range config.FileAssociations {
		if mimeTypes[association.Ext] != association.MIME || association.MIME == "" {
			t.Fatalf("unexpected association: %+v", association)
		}
		delete(mimeTypes, association.Ext)
		name := "示例 file." + association.Ext
		path := filepath.Join(dir, name)
		if err := os.WriteFile(path, nil, 0600); err != nil {
			t.Fatal(err)
		}
		arg := name
		if association.Ext == "csv" {
			slash := filepath.ToSlash(path)
			if filepath.VolumeName(path) != "" {
				slash = "/" + slash
			}
			arg = (&url.URL{Scheme: "file", Path: slash}).String()
		}
		args = append(args, arg)
		want = append(want, path)
	}
	app := tango.New(tango.Options{})
	events := app.ParseArgs(args, dir)
	if len(events) != 1 || events[0].Kind != tango.EventOpenFiles || !reflect.DeepEqual(events[0].Paths, want) {
		t.Fatalf("opening associated files = %+v; want %q", events, want)
	}
}
