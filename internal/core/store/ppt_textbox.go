package store

import (
	"slices"
	"strings"
)

type PPTTextBoxPreset struct {
	Name, Text string
	Vertical   bool
}

const pptTextBoxFile = "ppt-textboxes.json"

func (s *Store) PPTTextBoxPresets() ([]PPTTextBoxPreset, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.readPPTTextBoxPresets()
}

func (s *Store) readPPTTextBoxPresets() ([]PPTTextBoxPreset, error) {
	var presets []PPTTextBoxPreset
	_, err := s.load(pptTextBoxFile, &presets, nil)
	return presets, err
}

// SavePPTTextBoxPreset updates a named preset or appends a new one.
func (s *Store) SavePPTTextBoxPreset(preset PPTTextBoxPreset) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	presets, err := s.readPPTTextBoxPresets()
	if err != nil {
		return err
	}
	i := slices.IndexFunc(presets, func(p PPTTextBoxPreset) bool { return strings.EqualFold(p.Name, preset.Name) })
	if i < 0 {
		presets = append(presets, preset)
	} else {
		presets[i] = preset
	}
	return s.save(pptTextBoxFile, presets)
}
