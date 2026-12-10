package ops

import (
	"context"
	"encoding/hex"
	"io"
	"os"

	"github.com/pdfcpu/pdfcpu/pkg/api"
	"github.com/pdfcpu/pdfcpu/pkg/pdfcpu/types"

	"onepage-office/internal/core/ooxml/opc"
	"onepage-office/internal/core/pdf/atomicfile"
)

func PDFProperties(ctx context.Context, path, password string) (opc.Properties, error) {
	f, err := os.Open(path)
	if err != nil {
		return opc.Properties{}, err
	}
	defer f.Close()
	conf := pageConfig()
	conf.UserPW = password
	parsed, err := api.ReadValidateAndOptimize(ctx, f, conf, nil)
	if err != nil {
		return opc.Properties{}, err
	}
	return opc.Properties{Title: parsed.Title, Author: parsed.Author, Company: parsed.Properties["Company"], Keywords: parsed.Keywords}, nil
}

func SetPDFProperties(ctx context.Context, source, dest, password string, props opc.Properties) error {
	f, err := os.Open(source)
	if err != nil {
		return err
	}
	defer f.Close()
	conf := pageConfig()
	conf.UserPW = password
	parsed, err := api.ReadValidateAndOptimize(ctx, f, conf, nil)
	if err != nil {
		return err
	}
	var dict types.Dict
	if parsed.Info == nil {
		dict = types.Dict{}
		parsed.Info, err = parsed.IndRefForNewObject(dict)
	} else {
		dict, err = parsed.DereferenceDict(*parsed.Info)
	}
	if err != nil {
		return err
	}
	for key, value := range map[string]string{
		"Title": props.Title, "Author": props.Author, "Company": props.Company, "Keywords": props.Keywords,
	} {
		if value == "" {
			delete(dict, key)
		} else {
			dict[key] = types.HexLiteral(hex.EncodeToString([]byte(types.EncodeUTF16String(value))))
		}
	}
	return atomicfile.Write(ctx, dest, func(w io.Writer) error {
		return api.Write(ctx, parsed, w, conf)
	})
}
