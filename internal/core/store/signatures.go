package store

import (
	"bytes"
	"errors"
	"image/png"
	"os"
	"path/filepath"
)

const maxSignatures = 24

func (s *Store) Signatures() ([][]byte, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.signatures()
}

func (s *Store) SaveSignature(image []byte) error {
	if len(image) > 2<<20 {
		return errors.New("签名图片太大")
	}
	if _, err := png.DecodeConfig(bytes.NewReader(image)); err != nil {
		return err
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	list, err := s.signatures()
	if err != nil {
		return err
	}
	for _, saved := range list {
		if bytes.Equal(saved, image) {
			return nil
		}
	}
	list = append([][]byte{image}, list...)
	dir := filepath.Join(s.dir, "signatures")
	if err := os.MkdirAll(dir, 0700); err != nil {
		return err
	}
	storage := Store{dir: dir}
	return storage.save("images.json", list[:min(len(list), maxSignatures)])
}

func (s *Store) signatures() ([][]byte, error) {
	if s.dir == "" {
		return nil, errors.New("本地存储目录不可用")
	}
	storage := Store{dir: filepath.Join(s.dir, "signatures")}
	var list [][]byte
	_, err := storage.load("images.json", &list, nil)
	return list[:min(len(list), maxSignatures)], err
}
