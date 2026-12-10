package engine

import (
	"context"
	"errors"
	"math"
	"slices"
	"strings"

	"github.com/pdfcpu/pdfcpu/pkg/pdfcpu/types"
)

type BookmarkEdit struct {
	Operation string
	Path      []int
	Title     string
	Page      int
	Position  Point
}

type bookmarkNode struct {
	ref      types.IndirectRef
	dict     types.Dict
	children []*bookmarkNode
}

func EditPDFBookmark(ctx context.Context, doc Doc, edit BookmarkEdit) ([]byte, error) {
	if edit.Operation == "add" || edit.Operation == "child" || edit.Operation == "rename" {
		edit.Title = strings.TrimSpace(edit.Title)
		if edit.Title == "" || len(edit.Title) > 4096 {
			return nil, errors.New("pdf: invalid bookmark title")
		}
	}
	return editPDFField(ctx, doc, 0, func(p *annotPage) error {
		cat, err := p.doc.Catalog()
		if err != nil {
			return err
		}
		root, err := p.doc.DereferenceDict(cat["Outlines"])
		if err != nil {
			return err
		}
		rootRef, ok := cat["Outlines"].(types.IndirectRef)
		if root == nil || !ok {
			if edit.Operation != "add" {
				return errors.New("pdf: no bookmarks to edit")
			}
			if root == nil {
				root = types.Dict{"Type": types.Name("Outlines")}
			}
			ref, err := p.doc.IndRefForNewObject(root)
			if err != nil {
				return err
			}
			rootRef = *ref
			cat["Outlines"] = rootRef
		}
		tree, err := p.readBookmarkNodes(ctx, root["First"], 0, make(map[types.IndirectRef]bool))
		if err != nil {
			return err
		}
		var destination types.Array
		if edit.Operation == "add" || edit.Operation == "child" || edit.Operation == "position" {
			destination, err = p.bookmarkPosition(ctx, doc.(*pdfDoc), edit)
			if err != nil {
				return err
			}
		}
		if err := p.applyBookmarkEdit(&tree, edit, destination); err != nil {
			return err
		}
		if len(tree) == 0 {
			delete(cat, "Outlines")
		} else {
			writeBookmarkNodes(root, rootRef, tree)
		}
		return nil
	})
}

func (p *annotPage) readBookmarkNodes(ctx context.Context, next types.Object, depth int, visited map[types.IndirectRef]bool) ([]*bookmarkNode, error) {
	var out []*bookmarkNode
	for next != nil {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		ref, ok := next.(types.IndirectRef)
		if !ok || depth >= 64 || len(visited) >= 10_000 || visited[ref] {
			return nil, errors.New("pdf: malformed bookmark tree")
		}
		visited[ref] = true
		dict, err := p.doc.DereferenceDict(ref)
		if err != nil || dict == nil {
			return nil, errors.New("pdf: invalid bookmark object")
		}
		children, err := p.readBookmarkNodes(ctx, dict["First"], depth+1, visited)
		if err != nil {
			return nil, err
		}
		out = append(out, &bookmarkNode{ref, dict, children})
		next = dict["Next"]
	}
	return out, nil
}

func (p *annotPage) bookmarkPosition(ctx context.Context, d *pdfDoc, edit BookmarkEdit) (types.Array, error) {
	g, err := d.geometry(edit.Page)
	if err != nil {
		return nil, err
	}
	pt := edit.Position
	if math.IsNaN(pt.X+pt.Y) || pt.X < 0 || pt.X > g.width || pt.Y < 0 || pt.Y > g.height {
		return nil, errors.New("pdf: invalid bookmark position")
	}
	pdf := g.toPDF(pt)
	_, ref, _, err := p.doc.PageDict(ctx, edit.Page+1, false)
	if err != nil {
		return nil, err
	}
	return types.Array{*ref, types.Name("XYZ"), types.Float(pdf.X), types.Float(pdf.Y), nil}, nil
}

func (p *annotPage) applyBookmarkEdit(tree *[]*bookmarkNode, edit BookmarkEdit, dest types.Array) error {
	newNode := func() (*bookmarkNode, error) {
		d := types.Dict{"Title": pdfString(edit.Title), "Dest": dest}
		ref, err := p.doc.IndRefForNewObject(d)
		if err != nil {
			return nil, err
		}
		return &bookmarkNode{ref: *ref, dict: d}, nil
	}
	if edit.Operation == "add" {
		item, err := newNode()
		if err == nil {
			*tree = append(*tree, item)
		}
		return err
	}
	if len(edit.Path) == 0 {
		return errors.New("pdf: select a bookmark")
	}
	level := tree
	var above *[]*bookmarkNode
	parentIndex := 0
	for _, i := range edit.Path[:len(edit.Path)-1] {
		if i < 0 || i >= len(*level) {
			return errors.New("pdf: bookmark no longer exists")
		}
		above, parentIndex, level = level, i, &(*level)[i].children
	}
	i := edit.Path[len(edit.Path)-1]
	if i < 0 || i >= len(*level) {
		return errors.New("pdf: bookmark no longer exists")
	}
	item := (*level)[i]
	switch edit.Operation {
	case "child":
		child, err := newNode()
		if err != nil {
			return err
		}
		item.children = append(item.children, child)
	case "rename":
		item.dict["Title"] = pdfString(edit.Title)
	case "delete":
		*level = slices.Delete(*level, i, i+1)
	case "position":
		delete(item.dict, "A")
		item.dict["Dest"] = dest
	case "up":
		if i == 0 {
			return errors.New("pdf: bookmark is already first")
		}
		(*level)[i-1], (*level)[i] = item, (*level)[i-1]
	case "down":
		if i+1 == len(*level) {
			return errors.New("pdf: bookmark is already last")
		}
		(*level)[i+1], (*level)[i] = item, (*level)[i+1]
	case "promote":
		if above == nil {
			return errors.New("pdf: bookmark is already at the top level")
		}
		*level = slices.Delete(*level, i, i+1)
		*above = slices.Insert(*above, parentIndex+1, item)
	case "demote":
		if i == 0 {
			return errors.New("pdf: no previous bookmark to become parent")
		}
		parent := (*level)[i-1]
		parent.children = append(parent.children, item)
		*level = slices.Delete(*level, i, i+1)
	default:
		return errors.New("pdf: unknown bookmark operation")
	}
	return nil
}

// Returns the number of visible descendants for the PDF outline Count entry.
func writeBookmarkNodes(parent types.Dict, parentRef types.IndirectRef, nodes []*bookmarkNode) int {
	if len(nodes) == 0 {
		delete(parent, "First")
		delete(parent, "Last")
		delete(parent, "Count")
		return 0
	}
	count := 0
	for i, node := range nodes {
		d := node.dict
		d["Parent"] = parentRef
		if i == 0 {
			delete(d, "Prev")
		} else {
			d["Prev"] = nodes[i-1].ref
		}
		if i+1 == len(nodes) {
			delete(d, "Next")
		} else {
			d["Next"] = nodes[i+1].ref
		}
		childCount := writeBookmarkNodes(d, node.ref, node.children)
		count += 1 + max(0, childCount)
	}
	if previous, ok := parent["Count"].(types.Integer); ok && previous < 0 {
		count = -count
	}
	parent["First"], parent["Last"], parent["Count"] = nodes[0].ref, nodes[len(nodes)-1].ref, types.Integer(count)
	return count
}
