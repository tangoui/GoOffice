package docview

import (
	"slices"

	"onepage-office/internal/core/i18n"
	"onepage-office/internal/core/ooxml/docx"
)

// EditSmartArt changes a diagram in a single undoable operation.
func (e *Editor) EditSmartArt(old *docx.Image, values []string) error {
	for _, ref := range e.paragraphs {
		inlines, found, err := e.smartArtInlines(ref.p.Inlines, old, values)
		if err != nil {
			return err
		}
		if found {
			if inlines != nil {
				e.apply([]action{e.setParagraph(ref.pos, ref.p, ref.p.Props, inlines)}, e.Selection, timeZero)
			}
			return nil
		}
	}
	return i18n.Error("docview.theSmartartNoLongerExists")
}

func (e *Editor) smartArtInlines(inlines []docx.Inline, old *docx.Image, values []string) ([]docx.Inline, bool, error) {
	for i, inline := range inlines {
		var next docx.Inline
		if inline == old {
			drawing, err := e.Document.EditSmartArt(old, values)
			if err != nil || drawing == old {
				return nil, true, err
			}
			next = drawing
		} else {
			var children []docx.Inline
			switch node := inline.(type) {
			case *docx.Hyperlink:
				children = node.Inlines
			case *docx.Ins:
				children = node.Inlines
			case *docx.Del:
				children = node.Inlines
			case *docx.Field:
				children = node.Inlines
			default:
				continue
			}
			replacement, found, err := e.smartArtInlines(children, old, values)
			if err != nil || found && replacement == nil {
				return nil, found, err
			}
			if !found {
				continue
			}
			switch node := inline.(type) {
			case *docx.Hyperlink:
				copy := *node
				copy.Inlines = replacement
				next = &copy
			case *docx.Ins:
				copy := *node
				copy.Inlines = replacement
				next = &copy
			case *docx.Del:
				copy := *node
				copy.Inlines = replacement
				next = &copy
			case *docx.Field:
				copy := *node
				copy.Inlines = replacement
				next = &copy
			}
		}
		result := slices.Clone(inlines)
		result[i] = next
		return result, true, nil
	}
	return nil, false, nil
}
