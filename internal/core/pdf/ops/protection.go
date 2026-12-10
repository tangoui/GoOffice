package ops

import (
	"context"
	"errors"
	"io"
	"os"

	"github.com/pdfcpu/pdfcpu/pkg/api"
	"github.com/pdfcpu/pdfcpu/pkg/pdfcpu/model"

	"onepage-office/internal/core/pdf/atomicfile"
)

type PDFPermissions struct {
	Print, Copy, Annotate, Edit bool
}

var UnrestrictedPDF = PDFPermissions{Print: true, Copy: true, Annotate: true, Edit: true}

func ProtectPDF(ctx context.Context, source, dest, oldUser, oldOwner, user, owner string, permissions PDFPermissions) error {
	if owner == "" {
		return errors.New("请输入权限密码")
	}
	conf := pageConfig()
	conf.EncryptUsingAES, conf.EncryptKeyLength = true, 256
	conf.UserPW, conf.OwnerPW = user, owner
	conf.Permissions = model.PermissionsNone
	if permissions.Print {
		conf.Permissions |= model.PermissionPrintRev2 | model.PermissionPrintRev3
	}
	if permissions.Copy {
		conf.Permissions |= model.PermissionExtract | model.PermissionExtractRev3
	}
	if permissions.Annotate {
		conf.Permissions |= model.PermissionModAnnFillForm
	}
	if permissions.Edit {
		conf.Permissions |= model.PermissionModify | model.PermissionFillRev3 | model.PermissionAssembleRev3
	}
	in, err := os.Open(source)
	if err != nil {
		return err
	}
	defer in.Close()
	return atomicfile.Write(ctx, dest, func(w io.Writer) error {
		if oldUser == "" && oldOwner == "" {
			return api.Encrypt(ctx, in, w, conf)
		}
		plain, err := os.CreateTemp("", "onepage-office-pdf-plain-*")
		if err != nil {
			return err
		}
		defer os.Remove(plain.Name())
		defer plain.Close()
		old := pageConfig()
		old.UserPW, old.OwnerPW = oldUser, oldOwner
		if err := api.Decrypt(ctx, in, plain, old); err != nil {
			return err
		}
		if _, err := plain.Seek(0, io.SeekStart); err != nil {
			return err
		}
		return api.Encrypt(ctx, plain, w, conf)
	})
}

// RemovePDFProtection writes a decrypted copy using the current credentials.
func RemovePDFProtection(ctx context.Context, source, dest, user, owner string) error {
	in, err := os.Open(source)
	if err != nil {
		return err
	}
	defer in.Close()
	conf := pageConfig()
	conf.UserPW, conf.OwnerPW = user, owner
	return atomicfile.Write(ctx, dest, func(out io.Writer) error {
		return api.Decrypt(ctx, in, out, conf)
	})
}
