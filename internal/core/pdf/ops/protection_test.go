package ops

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/pdfcpu/pdfcpu/pkg/api"
	"github.com/pdfcpu/pdfcpu/pkg/pdfcpu/model"
)

func TestPdfEncryptPermissions(t *testing.T) {
	in := filepath.Join("..", "testdata", "simple.pdf")
	out := filepath.Join(t.TempDir(), "protected.pdf")
	want := PDFPermissions{Annotate: true}
	if err := ProtectPDF(t.Context(), in, out, "", "", "user", "owner", want); err != nil {
		t.Fatal(err)
	}
	conf := model.NewStatelessConfiguration()
	conf.UserPW, conf.OwnerPW = "user", "owner"
	flags, err := api.GetPermissionsFile(t.Context(), out, conf)
	if err != nil || flags == nil || uint16(*flags) != uint16(model.PermissionsNone|model.PermissionModAnnFillForm) {
		t.Fatalf("permissions = %v, %v", flags, err)
	}
	if err := api.ValidateFile(t.Context(), out, nil, nil); err == nil {
		t.Fatal("protected PDF validated without a password")
	}
	if err := api.ValidateFile(t.Context(), out, conf, nil); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(in); err != nil {
		t.Fatal(err)
	}
}
