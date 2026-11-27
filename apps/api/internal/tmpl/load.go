package tmpl

import (
	"bytes"
	"fmt"
	"os"
	"path/filepath"
	"sort"

	"gopkg.in/yaml.v3"
)

// Registry holds loaded templates (immutable after load, safe for concurrent reads).
type Registry struct {
	bySlug map[string]*Template
	list   []*Template
}

// Parse decodes and validates a single YAML template.
func Parse(raw []byte) (*Template, error) {
	dec := yaml.NewDecoder(bytes.NewReader(raw))
	dec.KnownFields(true)
	var t Template
	if err := dec.Decode(&t); err != nil {
		return nil, err
	}
	if err := Validate(&t); err != nil {
		return nil, err
	}
	return &t, nil
}

// LoadDir loads every *.yaml template in dir.
func LoadDir(dir string) (*Registry, error) {
	paths, err := filepath.Glob(filepath.Join(dir, "*.yaml"))
	if err != nil {
		return nil, err
	}
	var list []*Template
	seen := map[string]bool{}
	for _, p := range paths {
		raw, err := os.ReadFile(p)
		if err != nil {
			return nil, err
		}
		t, err := Parse(raw)
		if err != nil {
			return nil, fmt.Errorf("%s: %w", filepath.Base(p), err)
		}
		if seen[t.Slug] {
			return nil, fmt.Errorf("duplicate slug %q", t.Slug)
		}
		seen[t.Slug] = true
		list = append(list, t)
	}
	return NewRegistry(list), nil
}

// NewRegistry builds a registry sorted in catalog order.
func NewRegistry(ts []*Template) *Registry {
	r := &Registry{bySlug: map[string]*Template{}, list: append([]*Template(nil), ts...)}
	sort.SliceStable(r.list, func(i, j int) bool { return r.list[i].Order < r.list[j].Order })
	for _, t := range r.list {
		r.bySlug[t.Slug] = t
	}
	return r
}

// Get returns a template by slug.
func (r *Registry) Get(slug string) (*Template, bool) {
	t, ok := r.bySlug[slug]
	return t, ok
}

// List returns templates in catalog order.
func (r *Registry) List() []*Template { return r.list }
