package agile

import (
	"bytes"
	"errors"
	"os"
	"path/filepath"
	"testing"

	"github.com/xuri/excelize/v2"
)

func TestOfficeAgileEncryptRoundTrip(t *testing.T) {
	file := filepath.Join("..", "testdata", "basic.docx")
	original, err := os.ReadFile(file)
	if err != nil {
		t.Fatal(err)
	}
	out := filepath.Join(t.TempDir(), "protected.docx")
	const password = "测试🔒-123"
	if err := ProtectFile(t.Context(), file, out, password); err != nil {
		t.Fatal(err)
	}
	data, err := os.ReadFile(out)
	if err != nil || !IsEncrypted(data) {
		t.Fatalf("wanted encrypted compound file: %v", err)
	}
	if _, err := Decrypt(data, "wrong"); !errors.Is(err, ErrPassword) {
		t.Fatalf("wrong password = %v", err)
	}
	if _, err := Decrypt(data, ""); !errors.Is(err, ErrPassword) {
		t.Fatalf("missing password = %v", err)
	}
	got, err := Decrypt(data, password)
	if err != nil || !bytes.Equal(got, original) {
		t.Fatalf("decrypt returned %d bytes, error %v", len(got), err)
	}
	independent, err := excelize.Decrypt(data, &excelize.Options{Password: password})
	if err != nil || len(independent) < len(original) || len(independent)-len(original) > 15 || !bytes.Equal(independent[:len(original)], original) {
		t.Fatalf("independent Agile reader returned %d bytes, error %v", len(independent), err)
	}
}
