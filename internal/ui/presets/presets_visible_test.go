package presets

import (
	"errors"
	"strings"
	"testing"
)

func TestBulkDeleteActsOnlyOnSelectedRowsThatAreVisible(t *testing.T) {
	f := newFixture(t, sample(), "a/deploy", "b/build").init()
	f.keys("space", "down", "space") // dev and prod selected
	f.keys("/", "d", "e", "v", "enter")
	if sub := f.s.Subtitle(); !strings.Contains(sub, "1 selected") || !strings.Contains(sub, "1 hidden") {
		t.Fatalf("subtitle %q", sub)
	}
	f.keys("d")
	f.expect("Delete preset dev for a/deploy? y/n")
	f.keys("y")
	if len(f.store.deleted) != 1 || f.store.deleted[0] != "a/deploy/dev" {
		t.Fatalf("deleted %v", f.store.deleted)
	}
	f.keys("esc")
	f.expect("prod")
}

func TestCatalogErrorKeepsPresetsListedWithAWarning(t *testing.T) {
	f := newFixture(t, sample(), "a/deploy")
	f.jobErr = errors.New("no catalog")
	f.init()
	f.expect("catalog unavailable: no catalog", "a/deploy", "b/build", "gone/job", "prod", "nightly", "old")
	f.expectNot("MISSING", "Could not read")
	f.keys("enter", "r")
	if len(f.opened) != 0 || f.s.renaming {
		t.Fatal("enter or r acted without a catalog")
	}
	if len(f.asked) != 0 {
		t.Fatalf("parameters were loaded: %v", f.asked)
	}
	f.keys("/", "n", "i", "g", "enter")
	f.expect("nightly")
	f.expectNot("prod")
	f.keys("space", "d")
	f.expect("Delete preset nightly for b/build? y/n")
	f.keys("y")
	if len(f.store.deleted) != 1 || f.store.deleted[0] != "b/build/nightly" {
		t.Fatalf("deleted %v", f.store.deleted)
	}
}
