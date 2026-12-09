// Package fidelity implements corpus validation and visual comparison.
package fidelity

import (
	"encoding/csv"
	"encoding/hex"
	"fmt"
	"io"
	"io/fs"
	"net/url"
	"path"
	"slices"
	"strings"
)

type Entry struct {
	Path, SHA256, License, Source string
}

func (e Entry) Format() string { return strings.ToLower(strings.TrimPrefix(path.Ext(e.Path), ".")) }

func ReadManifest(r io.Reader) ([]Entry, error) {
	reader := csv.NewReader(r)
	reader.Comma = '\t'
	reader.FieldsPerRecord = 4
	header, err := reader.Read()
	if err != nil || !slices.Equal(header, []string{"path", "sha256", "license", "source"}) {
		return nil, fmt.Errorf("invalid corpus manifest header")
	}
	var entries []Entry
	seenPaths, seenHashes := map[string]bool{}, map[string]bool{}
	for line := 2; ; line++ {
		record, err := reader.Read()
		if err == io.EOF {
			break
		}
		if err != nil {
			return nil, err
		}
		e := Entry{record[0], strings.ToLower(record[1]), record[2], record[3]}
		if !fs.ValidPath(e.Path) || strings.ContainsAny(e.Path, "\\:") || seenPaths[strings.ToLower(e.Path)] {
			return nil, fmt.Errorf("manifest line %d: invalid or duplicate path %q", line, e.Path)
		}
		switch e.Format() {
		case "docx", "xlsx", "pptx", "pdf":
		default:
			return nil, fmt.Errorf("manifest line %d: unsupported format %q", line, e.Format())
		}
		if digest, err := hex.DecodeString(e.SHA256); err != nil || len(digest) != 32 || seenHashes[e.SHA256] {
			return nil, fmt.Errorf("manifest line %d: invalid or duplicate SHA-256", line)
		}
		source, err := url.Parse(e.Source)
		if err != nil || source.Scheme != "https" || source.Host == "" || strings.TrimSpace(e.License) == "" {
			return nil, fmt.Errorf("manifest line %d: missing license or HTTPS source", line)
		}
		seenPaths[strings.ToLower(e.Path)], seenHashes[e.SHA256] = true, true
		entries = append(entries, e)
	}
	if len(entries) == 0 {
		return nil, fmt.Errorf("empty corpus manifest")
	}
	return entries, nil
}
