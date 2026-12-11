package presetview

import (
	"github.com/charmbracelet/lipgloss"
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
	want := []string{"DRY = true", "ENV = prod", "PW  = (asked when triggering)"}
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
		"DRY    = yes (no longer a choice)",
		"GONE   = x (no longer a parameter)",
		"REGION = mars (no longer a choice)",
		"PW     = (asked when triggering)",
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
	if len(got) != 1 || lipgloss.Width(got[0]) != 30 || !strings.HasSuffix(got[0], "…") || !strings.HasPrefix(got[0], "ENV = abc") {
		t.Fatalf("got %q", got)
	}
	// The flag survives the cut.
	got = Lines(defs(), map[string]string{"REGION": strings.Repeat("m", 60)}, 40)
	if !strings.HasSuffix(got[0], "… (no longer a choice)") || lipgloss.Width(got[0]) > 40 {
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

// eqCol is the screen column of the "=" in a line.
func eqCol(l string) int {
	i := strings.Index(l, " = ")
	if i < 0 {
		return -1
	}
	return lipgloss.Width(l[:i])
}

func TestEqualsSignsAlignWithWideNamesAndCutValues(t *testing.T) {
	d := []jenkins.ParamDef{{Name: "A", Type: "string"}, {Name: "LONGER_NAME", Type: "string"}, {Name: "名前です", Type: "string"}, {Name: "E", Type: "string", Default: "d"}}
	vals := map[string]string{"A": "1", "LONGER_NAME": strings.Repeat("v", 200), "名前です": "日本語日本語日本語日本語", "E": ""}
	for _, w := range []int{0, 40, 24} {
		got := Lines(d, vals, w)
		if len(got) != 4 {
			t.Fatalf("w=%d got %q", w, got)
		}
		want := eqCol(got[0])
		for _, l := range got {
			if eqCol(l) != want {
				t.Errorf("w=%d misaligned %q (want col %d):\n%s", w, l, want, strings.Join(got, "\n"))
			}
			if w > 0 && lipgloss.Width(l) > w {
				t.Errorf("w=%d line overshoots: %q (%d)", w, l, lipgloss.Width(l))
			}
		}
	}
}

func TestNameColumnCappedAtAThirdOfWidth(t *testing.T) {
	d := []jenkins.ParamDef{{Name: "ENV", Type: "string"}}
	got := Lines(d, map[string]string{"ENV": "x", strings.Repeat("N", 50): "y"}, 60)
	for _, l := range got {
		if eqCol(l) != 20 {
			t.Errorf("name column not capped at a third: %q (col %d)", l, eqCol(l))
		}
	}
}

func TestFormatKeepsStyledValue(t *testing.T) {
	got := Format([]Pair{{Name: "A", Value: "\x1b[31mred\x1b[0m"}, {Name: "BB", Value: "x"}}, 30)
	if lipgloss.Width(got[0]) != lipgloss.Width("A  = red") || eqCol(got[0]) != eqCol(got[1]) {
		t.Fatalf("got %q", got)
	}
}
