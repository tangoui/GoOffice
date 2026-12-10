package engine

import (
	"context"
	"encoding/json"
	"errors"
	"io"
)

type annotationTransfer struct {
	Version int             `json:"version"`
	Pages   map[int][]Annot `json:"pages"`
}

// ExportAnnotationTransfer retains annotations, including custom image stamps
// and replies, in a round-trippable OnePage interchange file.
func ExportAnnotationTransfer(ctx context.Context, doc Doc, w io.Writer) error {
	packet := annotationTransfer{Version: 1, Pages: make(map[int][]Annot)}
	for page := range doc.PageCount() {
		annots, err := doc.Annotations(ctx, page)
		if err != nil {
			return err
		}
		if len(annots) != 0 {
			packet.Pages[page] = annots
		}
	}
	return json.NewEncoder(w).Encode(packet)
}

func ImportAnnotationTransfer(ctx context.Context, doc Doc, r io.Reader) ([]byte, error) {
	const limit = 64 << 20
	limited := &io.LimitedReader{R: r, N: limit + 1}
	dec := json.NewDecoder(limited)
	var data annotationTransfer
	if err := dec.Decode(&data); err != nil {
		return nil, err
	}
	if err := dec.Decode(new(any)); err != io.EOF || limited.N <= 0 || data.Version != 1 || len(data.Pages) == 0 {
		return nil, errors.New("pdf: invalid annotation transfer file")
	}
	return importAnnotations(ctx, doc, data.Pages)
}

func importAnnotations(ctx context.Context, doc Doc, pages map[int][]Annot) ([]byte, error) {
	if len(pages) == 0 {
		return nil, errors.New("pdf: no supported annotations in transfer file")
	}
	for page, items := range pages {
		if page < 0 || page >= doc.PageCount() {
			return nil, ErrPage
		}
		for _, a := range items {
			if err := validateAnnot(a); err != nil {
				return nil, err
			}
		}
	}
	copyDoc, err := CopyDocument(ctx, doc)
	if err != nil {
		return nil, err
	}
	defer copyDoc.Close()
	for page := range doc.PageCount() {
		items := pages[page]
		for _, a := range items {
			a.ID, a.ReplyTo = "", ""
			id, err := copyDoc.AddAnnot(ctx, page, a)
			if err != nil {
				return nil, err
			}
			for _, reply := range a.Replies {
				note := Annot{Type: "note", Rect: a.Rect, Color: a.Color, Author: reply.Author, Contents: reply.Text,
					Modified: reply.Modified, ReplyTo: id}
				if _, err := copyDoc.AddAnnot(ctx, page, note); err != nil {
					return nil, err
				}
			}
		}
	}
	return copyDoc.(*pdfDoc).source, nil
}
