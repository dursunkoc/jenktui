package config

import (
	"errors"
	"fmt"
	"os"
	"sort"
	"strings"
	"time"

	toml "github.com/pelletier/go-toml/v2"
)

// PresetFile is the presets.toml at Path. Every call reads the file, and
// Save and Delete write it back, so two jenktui processes do not overwrite
// each other's presets with stale data. It knows nothing about parameter
// types: passwords are removed by the caller before Save.
type PresetFile struct{ Path string }

type presetEntry struct {
	Job    string            `toml:"job"`
	Name   string            `toml:"name"`
	Values map[string]string `toml:"values"`
	// LastUsed is RFC 3339; empty (or unparseable) means never used.
	LastUsed string `toml:"last_used,omitempty"`
}

// PresetInfo is one preset of one job, as ListAll returns it. A zero LastUsed
// means the preset was never used.
type PresetInfo struct {
	Job      string
	Name     string
	Values   map[string]string
	LastUsed time.Time
}

func (e presetEntry) lastUsed() time.Time {
	t, err := time.Parse(time.RFC3339, e.LastUsed)
	if err != nil {
		return time.Time{}
	}
	return t
}

type presetDoc struct {
	Items []presetEntry `toml:"preset"`
}

func (p PresetFile) read() (*presetDoc, error) {
	b, err := os.ReadFile(p.Path)
	if errors.Is(err, os.ErrNotExist) {
		return &presetDoc{}, nil
	}
	if err != nil {
		return nil, err
	}
	var d presetDoc
	if err := toml.Unmarshal(b, &d); err != nil {
		return nil, fmt.Errorf("parse %s: %w", p.Path, err)
	}
	return &d, nil
}

func (p PresetFile) write(d *presetDoc) error {
	b, err := toml.Marshal(d)
	if err != nil {
		return err
	}
	return writeFile(p.Path, b)
}

func cloneValues(v map[string]string) map[string]string {
	out := make(map[string]string, len(v))
	for k, s := range v {
		out[k] = s
	}
	return out
}

// Load returns job -> preset name -> values for the given jobs. A job without
// presets is absent from the result.
func (p PresetFile) Load(jobs []string) (map[string]map[string]map[string]string, error) {
	d, err := p.read()
	if err != nil {
		return nil, err
	}
	want := make(map[string]bool, len(jobs))
	for _, j := range jobs {
		want[j] = true
	}
	out := map[string]map[string]map[string]string{}
	for _, e := range d.Items {
		if !want[e.Job] {
			continue
		}
		if out[e.Job] == nil {
			out[e.Job] = map[string]map[string]string{}
		}
		// Hand edit: names differing only by case. The later one wins.
		for n := range out[e.Job] {
			if strings.EqualFold(n, e.Name) {
				delete(out[e.Job], n)
			}
		}
		out[e.Job][e.Name] = cloneValues(e.Values)
	}
	return out, nil
}

// Save stores values (job -> values) under name, replacing a preset of the
// same name (letter case ignored) for each of those jobs. A file that does
// not parse is returned as an error and left untouched.
func (p PresetFile) Save(name string, values map[string]map[string]string) error {
	if name == "" {
		return errors.New("preset name is required")
	}
	d, err := p.read()
	if err != nil {
		return err
	}
	jobs := make([]string, 0, len(values))
	for j := range values {
		jobs = append(jobs, j)
	}
	sort.Strings(jobs)
	for _, j := range jobs {
		entry := presetEntry{Job: j, Name: name, Values: cloneValues(values[j])}
		for _, e := range d.Items {
			if e.Job == j && strings.EqualFold(e.Name, name) {
				entry.LastUsed = e.LastUsed // replacing keeps when it was last used
			}
		}
		kept := d.Items[:0:0]
		placed := false
		for _, e := range d.Items {
			if e.Job == j && strings.EqualFold(e.Name, name) {
				if !placed {
					kept = append(kept, entry)
					placed = true
				}
				continue
			}
			kept = append(kept, e)
		}
		if !placed {
			kept = append(kept, entry)
		}
		d.Items = kept
	}
	return p.write(d)
}

// Delete removes the preset of that name (letter case ignored) for each job.
func (p PresetFile) Delete(name string, jobs []string) error {
	d, err := p.read()
	if err != nil {
		return err
	}
	in := make(map[string]bool, len(jobs))
	for _, j := range jobs {
		in[j] = true
	}
	kept := d.Items[:0:0]
	for _, e := range d.Items {
		if in[e.Job] && strings.EqualFold(e.Name, name) {
			continue
		}
		kept = append(kept, e)
	}
	if len(kept) == len(d.Items) {
		return nil
	}
	d.Items = kept
	return p.write(d)
}

// LastUsed returns job -> preset name -> last use for the given jobs. Presets
// never used are absent.
func (p PresetFile) LastUsed(jobs []string) (map[string]map[string]time.Time, error) {
	d, err := p.read()
	if err != nil {
		return nil, err
	}
	want := make(map[string]bool, len(jobs))
	for _, j := range jobs {
		want[j] = true
	}
	out := map[string]map[string]time.Time{}
	for _, e := range d.Items {
		t := e.lastUsed()
		if !want[e.Job] || t.IsZero() {
			continue
		}
		if out[e.Job] == nil {
			out[e.Job] = map[string]time.Time{}
		}
		out[e.Job][e.Name] = t
	}
	return out, nil
}

// ListAll returns every preset of every job, in file order.
func (p PresetFile) ListAll() ([]PresetInfo, error) {
	d, err := p.read()
	if err != nil {
		return nil, err
	}
	out := make([]PresetInfo, 0, len(d.Items))
	for _, e := range d.Items {
		out = append(out, PresetInfo{Job: e.Job, Name: e.Name, Values: cloneValues(e.Values), LastUsed: e.lastUsed()})
	}
	return out, nil
}

// MarkUsed records at as the last use of the preset of that name (letter case
// ignored) for each job that has it.
func (p PresetFile) MarkUsed(name string, jobs []string, at time.Time) error {
	d, err := p.read()
	if err != nil {
		return err
	}
	in := make(map[string]bool, len(jobs))
	for _, j := range jobs {
		in[j] = true
	}
	changed := false
	for i, e := range d.Items {
		if in[e.Job] && strings.EqualFold(e.Name, name) {
			d.Items[i].LastUsed = at.UTC().Format(time.RFC3339)
			changed = true
		}
	}
	if !changed {
		return nil
	}
	return p.write(d)
}

// Rename renames the preset oldName (letter case ignored) to newName for each
// of the jobs that has it. It refuses, leaving the file unchanged, a newName
// that another preset of any listed job already has (letter case ignored); a
// change of letter case alone is allowed.
func (p PresetFile) Rename(oldName, newName string, jobs []string) error {
	if newName == "" {
		return errors.New("preset name is required")
	}
	d, err := p.read()
	if err != nil {
		return err
	}
	in := make(map[string]bool, len(jobs))
	for _, j := range jobs {
		in[j] = true
	}
	for _, e := range d.Items {
		if in[e.Job] && strings.EqualFold(e.Name, newName) && !strings.EqualFold(e.Name, oldName) {
			return fmt.Errorf("a preset named %q already exists", e.Name)
		}
	}
	changed := false
	for i, e := range d.Items {
		if in[e.Job] && strings.EqualFold(e.Name, oldName) && e.Name != newName {
			d.Items[i].Name = newName
			changed = true
		}
	}
	if !changed {
		return nil
	}
	return p.write(d)
}
