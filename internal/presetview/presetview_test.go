package presetview

import (
	"reflect"
	"strings"
	"testing"

	"github.com/dursunkoc/jenktui/internal/jenkins"
)

func TestRenameRefusal(t *testing.T) {
	ex := []Existing{{Name: "prod", Job: "deploy"}, {Name: "Dev", Job: "build"}}
	cases := []struct{ old, new, want string }{
		{"prod", "", "preset name is required"},
		{"prod", "dev", `"dev" already exists for build`},
		{"prod", "PROD", ""}, // letter case alone
		{"prod", "stage", ""},
		{"prod", "prod", ""},
	}
	for _, c := range cases {
		if got := RenameRefusal(c.old, c.new, ex); got != c.want {
			t.Errorf("RenameRefusal(%q, %q) = %q, want %q", c.old, c.new, got, c.want)
		}
	}
}

func defs() []jenkins.ParamDef {
	return []jenkins.ParamDef{
		{Name: "ENV", Type: "string", Default: "dev"},
		{Name: "REGION", Type: "choice", Default: "us", Choices: []string{"us", "eu"}},
		{Name: "DRY", Type: "bool", Default: "false"},
		{Name: "PW", Type: "password"},
	}
}

func TestOnlyDifferingValuesAndPasswords(t *testing.T) {
	got := Lines(defs(), map[string]string{"ENV": "prod", "REGION": "us", "DRY": "TRUE"}, 80)
	want := []string{"DRY = true", "ENV = prod", "PW = (asked when triggering)"}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("got %q, want %q", got, want)
	}
}

func TestSameAsDefaults(t *testing.T) {
	d := defs()[:3]
	got := Lines(d, map[string]string{"ENV": "dev", "DRY": "False"}, 80)
	if !reflect.DeepEqual(got, []string{"(same as defaults)"}) {
		t.Fatalf("got %q", got)
	}
	if got := Lines(d, nil, 80); !reflect.DeepEqual(got, []string{"(same as defaults)"}) {
		t.Fatalf("nil values: %q", got)
	}
}

func TestSameAsDefaultsKeepsPasswordLine(t *testing.T) {
	got := Lines(defs(), map[string]string{"ENV": "dev"}, 80)
	want := []string{"(same as defaults)", "PW = (asked when triggering)"}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("got %q", got)
	}
}

func TestStaleFlags(t *testing.T) {
	got := Lines(defs(), map[string]string{"REGION": "mars", "DRY": "yes", "GONE": "x", "PW": "leak"}, 80)
	want := []string{
		"DRY = yes (no longer a choice)",
		"GONE = x (no longer a parameter)",
		"REGION = mars (no longer a choice)",
		"PW = (asked when triggering)",
	}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("got %q, want %q", got, want)
	}
	for _, l := range got {
		if strings.Contains(l, "leak") {
			t.Fatal("password value shown")
		}
	}
}

func TestLongValuesCut(t *testing.T) {
	long := strings.Repeat("abcdefghij", 10)
	got := Lines(defs()[:1], map[string]string{"ENV": long}, 30)
	if len(got) != 1 || len([]rune(got[0])) != 30 || !strings.HasSuffix(got[0], "…") || !strings.HasPrefix(got[0], "ENV = abc") {
		t.Fatalf("got %q", got)
	}
	// The flag survives the cut.
	got = Lines(defs(), map[string]string{"REGION": strings.Repeat("m", 60)}, 40)
	if !strings.HasSuffix(got[0], "… (no longer a choice)") || len([]rune(got[0])) > 40 {
		t.Fatalf("got %q", got)
	}
}

func TestNewlinesShownOnOneLine(t *testing.T) {
	d := []jenkins.ParamDef{{Name: "N", Type: "text", Default: ""}}
	got := Lines(d, map[string]string{"N": "a\nb"}, 80)
	if !reflect.DeepEqual(got, []string{"N = a⏎b"}) {
		t.Fatalf("got %q", got)
	}
}

func TestEmptyValueShown(t *testing.T) {
	got := Lines(defs()[:1], map[string]string{"ENV": ""}, 80)
	if !reflect.DeepEqual(got, []string{"ENV = (empty)"}) {
		t.Fatalf("got %q", got)
	}
}
