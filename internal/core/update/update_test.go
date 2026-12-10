package update

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"testing"
	"time"

	"github.com/tangoui/tango/service/updater"

	"onepage-office/internal/core/appinfo"
)

func TestUpdateRejectsBadSignature(t *testing.T) {
	source, _, _ := testRelease(t, []byte("old"), []byte("untrusted"), false)
	if release, err := source.Check(context.Background()); release != nil || !errors.Is(err, updater.ErrBadSignature) {
		t.Fatalf("Check = %v, %v; want signature rejection", release, err)
	}
}

func TestDeltaApply(t *testing.T) {
	old := bytes.Repeat([]byte("previous contents\n"), 2000)
	new := append(bytes.Clone(old), []byte("verified update\n")...)
	source, _, manifest := testRelease(t, old, new, true)
	payload, err := source.Download(context.Background(), manifest, t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	got, err := os.ReadFile(payload.Path)
	if err != nil || !payload.Patched || !bytes.Equal(got, new) {
		t.Fatalf("patched = %v, matching output = %v, error = %v", payload.Patched, bytes.Equal(got, new), err)
	}
}

func TestUpdateRollback(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("the AppImage replacement fixture uses Tango's Unix updater helper")
	}
	if config := os.Getenv("ONEPAGE_TEST_UPDATE_JOB"); config != "" {
		var job rollbackJob
		if err := json.Unmarshal([]byte(config), &job); err != nil {
			t.Fatal(err)
		}
		source := &updater.Updater{
			Version: appinfo.Version, Target: job.Target, StateDir: job.StateDir,
			ConfirmTimeout: time.Second,
		}
		if err := source.Apply(&job.Payload); err != nil {
			t.Fatal(err)
		}
		return
	}

	old, new := []byte("#!/bin/sh\nexit 0\n"), []byte("#!/bin/sh\nexit 1\n")
	source, target, release := testRelease(t, old, new, true)
	payload, err := source.Download(context.Background(), release, t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	job := rollbackJob{Target: source.Target, StateDir: source.StateDir, Payload: *payload}
	config, err := json.Marshal(job)
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, os.Args[0], "-test.run=^TestUpdateRollback$")
	cmd.Env = append(os.Environ(), "ONEPAGE_TEST_UPDATE_JOB="+string(config))
	if output, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("stage update: %v\n%s", err, output)
	}
	for ctx.Err() == nil {
		outcome, err := source.Confirm()
		if err != nil {
			t.Fatal(err)
		}
		if outcome.Status == updater.StatusRolledBack {
			got, err := os.ReadFile(target)
			if err != nil || !bytes.Equal(got, old) {
				t.Fatalf("rollback restored %q, error %v", got, err)
			}
			return
		}
		time.Sleep(50 * time.Millisecond)
	}
	t.Fatal("update helper did not report a rollback")
}

type rollbackJob struct {
	Target, StateDir string
	Payload          updater.Payload
}

func testRelease(t *testing.T, old, new []byte, trusted bool) (*updater.Updater, string, *updater.Release) {
	t.Helper()
	dir := t.TempDir()
	target := filepath.Join(dir, "GoOffice.AppImage")
	full := filepath.Join(dir, "release.AppImage")
	patch := filepath.Join(dir, "release.patch")
	delta, err := updater.Diff(old, new)
	if err != nil {
		t.Fatal(err)
	}
	for path, data := range map[string][]byte{target: old, full: new, patch: delta} {
		if err := os.WriteFile(path, data, 0700); err != nil {
			t.Fatal(err)
		}
	}
	fullFile, err := updater.FileInfo(full, "release.AppImage")
	if err != nil {
		t.Fatal(err)
	}
	patchFile, err := updater.FileInfo(patch, "release.patch")
	if err != nil {
		t.Fatal(err)
	}
	pub, key, err := updater.GenerateKey()
	if err != nil {
		t.Fatal(err)
	}
	if !trusted {
		_, key, err = updater.GenerateKey()
		if err != nil {
			t.Fatal(err)
		}
	}
	platform := fmt.Sprintf("%s-%s", runtime.GOOS, runtime.GOARCH)
	envelope, err := updater.SignManifest(key, &updater.Manifest{
		App: appinfo.ID, Version: "9.0.0", PubDate: time.Now().UTC(), Expires: time.Now().Add(time.Hour).UTC(),
		Platforms: map[string]updater.Asset{platform: {
			Format: updater.FormatAppImage, File: fullFile,
			Patches: []updater.PatchAsset{{From: appinfo.Version, File: patchFile}},
		}},
	})
	if err != nil {
		t.Fatal(err)
	}
	mux := http.NewServeMux()
	mux.HandleFunc("/latest.json", func(w http.ResponseWriter, _ *http.Request) { _, _ = w.Write(envelope) })
	mux.HandleFunc("/release.AppImage", func(w http.ResponseWriter, _ *http.Request) { _, _ = w.Write(new) })
	mux.HandleFunc("/release.patch", func(w http.ResponseWriter, _ *http.Request) { _, _ = w.Write(delta) })
	server := httptest.NewTLSServer(mux)
	t.Cleanup(server.Close)
	source, err := NewSource(server.URL+"/latest.json", pub, filepath.Join(dir, "state"))
	if err != nil {
		t.Fatal(err)
	}
	source.Client, source.Target = server.Client(), target
	if !trusted {
		return source, target, nil
	}
	rel, err := source.Check(context.Background())
	if err != nil || rel == nil {
		t.Fatalf("Check = %v, %v", rel, err)
	}
	return source, target, rel
}

func TestReleaseSourceConfigured(t *testing.T) {
	if _, err := NewSource(ManifestURL, PublicKey, t.TempDir()); err != nil {
		t.Fatalf("release update source: %v", err)
	}
}
