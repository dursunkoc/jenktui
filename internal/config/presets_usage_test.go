package config

import (
	"os"
	"path/filepath"
	"reflect"
	"runtime"
	"strings"
	"testing"
	"time"
)

var t0 = time.Date(2026, 3, 4, 5, 6, 7, 0, time.UTC)

func TestPresetsOldFileLoadsWithNeverUsed(t *testing.T) {
	p := presetFile(t)
	old := "[[preset]]\njob = \"a\"\nname = \"x\"\n[preset.values]\nENV = \"1\"\n"
	if err := os.MkdirAll(filepath.Dir(p.Path), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(p.Path, []byte(old), 0o600); err != nil {
		t.Fatal(err)
	}
	all, err := p.ListAll()
	if err != nil || len(all) != 1 || all["a"]["x"]["ENV"] != "1" {
		t.Fatalf("got %+v, %v", all, err)
	}
	lu, err := p.LastUsed([]string{"a"})
	if err != nil || len(lu) != 0 {
		t.Fatalf("got %v, %v", lu, err)
	}
}

func TestPresetsMarkUsedOnlyNamedJobs(t *testing.T) {
	p := presetFile(t)
	mustSave(t, p, "x", map[string]map[string]string{"a": {"E": "1"}, "b": {"E": "2"}})
	mustSave(t, p, "y", map[string]map[string]string{"a": {"E": "3"}})
	if err := p.MarkUsed("X", []string{"a"}, t0); err != nil {
		t.Fatal(err)
	}
	lu, err := p.LastUsed([]string{"a", "b"})
	if err != nil {
		t.Fatal(err)
	}
	want := map[string]map[string]time.Time{"a": {"x": t0}}
	if !reflect.DeepEqual(lu, want) {
		t.Fatalf("got %v want %v", lu, want)
	}
	all, _ := p.ListAll()
	if len(all) != 2 || len(all["a"]) != 2 || len(all["b"]) != 1 {
		t.Fatalf("entries lost: %+v", all)
	}
	raw, _ := os.ReadFile(p.Path)
	if !strings.Contains(string(raw), "2026-03-04T05:06:07Z") {
		t.Fatalf("not RFC 3339 in file:\n%s", raw)
	}
	fi, _ := os.Stat(p.Path)
	// Windows has no Unix permission bits: Go reports 0666 for any writable file.
	if runtime.GOOS != "windows" && fi.Mode().Perm() != 0o600 {
		t.Fatalf("mode %v", fi.Mode())
	}
}

func TestPresetsSaveKeepsLastUsed(t *testing.T) {
	p := presetFile(t)
	mustSave(t, p, "x", map[string]map[string]string{"a": {"E": "1"}})
	if err := p.MarkUsed("x", []string{"a"}, t0); err != nil {
		t.Fatal(err)
	}
	mustSave(t, p, "x", map[string]map[string]string{"a": {"E": "2"}})
	all, _ := p.ListAll()
	if len(all) != 1 || all["a"]["x"]["E"] != "2" {
		t.Fatalf("got %+v", all)
	}
	lu, _ := p.LastUsed([]string{"a"})
	if !lu["a"]["x"].Equal(t0) {
		t.Fatalf("last_used lost: %v", lu)
	}
}

func TestPresetsListAllEveryJob(t *testing.T) {
	p := presetFile(t)
	mustSave(t, p, "x", map[string]map[string]string{"a": {"E": "1"}, "b": {"E": "2"}})
	all, err := p.ListAll()
	if err != nil || len(all) != 2 {
		t.Fatalf("got %+v, %v", all, err)
	}
	if all["a"]["x"]["E"] != "1" || all["b"]["x"]["E"] != "2" {
		t.Fatalf("got %+v", all)
	}
	all["a"]["x"]["E"] = "mutated"
	again, _ := p.ListAll()
	if again["a"]["x"]["E"] == "mutated" {
		t.Fatal("ListAll must return copies")
	}
}

func TestPresetsRenameOnlyNamedJobs(t *testing.T) {
	p := presetFile(t)
	mustSave(t, p, "x", map[string]map[string]string{"a": {"E": "1"}, "b": {"E": "2"}})
	if err := p.MarkUsed("x", []string{"a"}, t0); err != nil {
		t.Fatal(err)
	}
	if err := p.Rename("x", "z", []string{"a"}); err != nil {
		t.Fatal(err)
	}
	got, _ := p.Load([]string{"a", "b"})
	if got["a"]["z"]["E"] != "1" || got["a"]["x"] != nil || got["b"]["x"]["E"] != "2" || got["b"]["z"] != nil {
		t.Fatalf("got %v", got)
	}
	lu, _ := p.LastUsed([]string{"a"})
	if !lu["a"]["z"].Equal(t0) {
		t.Fatalf("last_used lost: %v", lu)
	}
}

func TestPresetsRenameCaseOnlyAllowed(t *testing.T) {
	p := presetFile(t)
	mustSave(t, p, "stg", map[string]map[string]string{"a": {"E": "1"}})
	if err := p.Rename("stg", "STG", []string{"a"}); err != nil {
		t.Fatal(err)
	}
	got, _ := p.Load([]string{"a"})
	if got["a"]["STG"]["E"] != "1" || len(got["a"]) != 1 {
		t.Fatalf("got %v", got)
	}
}

func TestPresetsRenameRefusedLeavesFileUnchanged(t *testing.T) {
	p := presetFile(t)
	mustSave(t, p, "x", map[string]map[string]string{"a": {"E": "1"}, "b": {"E": "2"}})
	mustSave(t, p, "y", map[string]map[string]string{"b": {"E": "3"}})
	before, _ := os.ReadFile(p.Path)
	err := p.Rename("x", "Y", []string{"a", "b"})
	if err == nil || !strings.Contains(err.Error(), "already exists") {
		t.Fatalf("err = %v", err)
	}
	after, _ := os.ReadFile(p.Path)
	if string(before) != string(after) {
		t.Fatalf("file changed:\n%s\n--\n%s", before, after)
	}
	if err := p.Rename("x", "", []string{"a"}); err == nil || !strings.Contains(err.Error(), "required") {
		t.Fatalf("empty name err = %v", err)
	}
}
