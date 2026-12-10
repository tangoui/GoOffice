package pdfview

import (
	"context"
	"os"

	"onepage-office/internal/core/ooxml/opc"
	"onepage-office/internal/core/pdf/engine"
	"onepage-office/internal/core/pdf/ops"
)

// Password returns the credential used by this session, for local preview
// and save operations on the same document.
func (s *Session) Security() engine.Security {
	s.mu.Lock()
	defer s.mu.Unlock()
	return engine.SecurityOf(s.doc)
}

func (s *Session) Password() string {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.password
}

func (s *Session) Properties(ctx context.Context) (opc.Properties, error) {
	var properties opc.Properties
	err := s.WithDoc(func(doc engine.Doc) error {
		files, cleanup, err := s.stage()
		if err != nil {
			return err
		}
		defer cleanup()
		if err := doc.Save(ctx, files[0]); err != nil {
			return err
		}
		properties, err = ops.PDFProperties(ctx, files[0], s.password)
		return err
	})
	return properties, err
}

func (s *Session) SetProperties(value opc.Properties) error {
	return s.editPages(func(ctx context.Context, in, out string) error {
		return ops.SetPDFProperties(ctx, in, out, s.password, value)
	})
}

func (s *Session) Protect(ctx context.Context, owner, user, newOwner, newUser string, permissions ops.PDFPermissions) error {
	return s.rewriteProtection(ctx, newUser, func(source, dest string) error {
		return ops.ProtectPDF(ctx, source, dest, user, owner, newUser, newOwner, permissions)
	})
}

func (s *Session) RemoveProtection(ctx context.Context, owner string) error {
	return s.rewriteProtection(ctx, "", func(source, dest string) error {
		return ops.RemovePDFProtection(ctx, source, dest, s.password, owner)
	})
}

func (s *Session) rewriteProtection(ctx context.Context, newUser string, rewrite func(source, dest string) error) error {
	return s.WithDoc(func(doc engine.Doc) error {
		current, err := os.Stat(s.path)
		if err != nil || s.original == nil || !os.SameFile(current, s.original) ||
			current.Size() != s.original.Size() || !current.ModTime().Equal(s.original.ModTime()) {
			return ErrExternalChange
		}
		files, cleanup, err := s.stage()
		if err != nil {
			return err
		}
		defer cleanup()
		if err := doc.Save(ctx, files[0]); err != nil {
			return err
		}
		if err := rewrite(files[0], files[1]); err != nil {
			return err
		}
		next, err := s.eng.Open(ctx, files[1], newUser)
		if err != nil {
			return err
		}
		if err := s.save(ctx, next, s.path); err != nil {
			_ = next.Close()
			return err
		}
		_ = doc.Close()
		for _, entries := range [][]change{s.past, s.future} {
			for _, entry := range entries {
				if entry.discard != nil {
					entry.discard()
				}
			}
		}
		s.past, s.future = nil, nil
		s.doc, s.password = next, newUser
		s.rev++
		return nil
	})
}
