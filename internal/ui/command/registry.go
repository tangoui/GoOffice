package command

import (
	"fmt"
	"strings"
)

type Command struct {
	ID, Label, Shortcut, Keywords, Stage string
	Run                                  func(arg string)
	Enabled                              func() bool
	Checked                              func() bool
}

type Registry struct {
	byID  map[string]Command
	order []string
}

func New() *Registry {
	return &Registry{byID: make(map[string]Command)}
}

func (r *Registry) Register(c Command) {
	if _, exists := r.byID[c.ID]; exists {
		panic("duplicate command: " + c.ID)
	}
	r.byID[c.ID] = c
	r.order = append(r.order, c.ID)
}

// Lookup allows per-argument commands to override the command family.
func (r *Registry) Lookup(action string) (Command, bool) {
	if c, ok := r.byID[action]; ok {
		return c, true
	}
	id, _, _ := strings.Cut(action, ":")
	c, ok := r.byID[id]
	return c, ok
}

func (r *Registry) Run(action string) error {
	c, ok := r.Lookup(action)
	if !ok {
		return fmt.Errorf("unknown command %q", action)
	}
	if !c.available() || c.Run == nil {
		return fmt.Errorf("command %q is disabled", action)
	}
	_, arg, _ := strings.Cut(action, ":")
	c.Run(arg)
	return nil
}

func (r *Registry) State(action string) (enabled, checked bool, stage string) {
	c, ok := r.Lookup(action)
	if !ok {
		return false, false, ""
	}
	return c.available(), c.Checked != nil && c.Checked(), c.Stage
}

func (c Command) available() bool {
	return c.Stage == "" && (c.Enabled == nil || c.Enabled())
}

// RefreshLabels updates localized search metadata and keeps registered actions.
func (r *Registry) RefreshLabels(localized *Registry) {
	for id, translation := range localized.byID {
		if command, ok := r.byID[id]; ok {
			command.Label = translation.Label
			command.Keywords = translation.Keywords
			command.Shortcut = translation.Shortcut
			r.byID[id] = command
		}
	}
}

func (r *Registry) Search(q string) []Command {
	q = strings.ToLower(strings.TrimSpace(q))
	var labels, keywords []Command
	for _, id := range r.order {
		c := r.byID[id]
		if strings.Contains(strings.ToLower(c.Label), q) {
			labels = append(labels, c)
		} else if strings.Contains(strings.ToLower(c.Keywords), q) {
			keywords = append(keywords, c)
		}
	}
	return append(labels, keywords...)
}
