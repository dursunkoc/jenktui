package config

import (
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"github.com/dursunkoc/jenktui/internal/tokencmd"
)

func loadTOML(t *testing.T, body string) (*Config, error) {
	t.Helper()
	p := filepath.Join(t.TempDir(), "config.toml")
	if err := os.WriteFile(p, []byte("jenkins_url = \"https://j.example.com\"\n"+body), 0o600); err != nil {
		t.Fatal(err)
	}
	return Load(p)
}

func TestTokenCommandString(t *testing.T) {
	c, err := loadTOML(t, "token_command = \"printenv JENKINS_TOKEN\"\n")
	if err != nil {
		t.Fatal(err)
	}
	want, _ := tokencmd.Parse("printenv JENKINS_TOKEN")
	got, ok := c.TokenCmd()
	if !ok || !reflect.DeepEqual(got, want) {
		t.Fatalf("got %+v %v", got, ok)
	}
}

func TestTokenCommandArray(t *testing.T) {
	c, err := loadTOML(t, "token_command = [\"op\", \"read\", \"op://Work/Jenkins/token\"]\n")
	if err != nil {
		t.Fatal(err)
	}
	want, _ := tokencmd.Parse([]string{"op", "read", "op://Work/Jenkins/token"})
	got, ok := c.TokenCmd()
	if !ok || !reflect.DeepEqual(got, want) {
		t.Fatalf("got %+v %v", got, ok)
	}
}

func TestTokenCommandUnset(t *testing.T) {
	c, err := loadTOML(t, "")
	if err != nil {
		t.Fatal(err)
	}
	if _, ok := c.TokenCmd(); ok {
		t.Fatal("unset token_command must report ok=false")
	}
}

func TestTokenCommandRejected(t *testing.T) {
	for name, body := range map[string]string{
		"blank string":     "token_command = \"   \"\n",
		"empty string":     "token_command = \"\"\n",
		"empty array":      "token_command = []\n",
		"blank first item": "token_command = [\" \", \"x\"]\n",
		"number":           "token_command = 5\n",
		"table":            "[token_command]\na = 1\n",
		"mixed array":      "token_command = [\"a\", 1]\n",
		"bool":             "token_command = true\n",
	} {
		if _, err := loadTOML(t, body); err == nil {
			t.Errorf("%s: expected error", name)
		}
	}
	_, err := loadTOML(t, "token_command = 5\n")
	if err == nil || !strings.Contains(err.Error(), "token_command must be a string or an array of strings") {
		t.Fatalf("error text: %v", err)
	}
}

func TestTokenCommandErrorTextsComeFromTokencmd(t *testing.T) {
	blank := "token_command must not be blank"
	shape := "token_command must be a string or an array of strings"
	for body, want := range map[string]string{
		"token_command = \"  \"\n":         blank,
		"token_command = []\n":             blank,
		"token_command = [\" \", \"x\"]\n": blank,
		"token_command = [\"a\", 1]\n":     shape,
		"token_command = 5\n":              shape,
	} {
		_, err := loadTOML(t, body)
		if err == nil || !strings.HasSuffix(err.Error(), want) {
			t.Errorf("%q: got %v, want suffix %q", body, err, want)
		}
	}
}

func TestTokenCommandWithoutUsernameAllowed(t *testing.T) {
	if _, err := loadTOML(t, "token_command = \"x\"\n"); err != nil {
		t.Fatal(err)
	}
}

func TestTokenCommandSaveKeepsForm(t *testing.T) {
	for name, line := range map[string]string{
		"string": "token_command = \"printenv T\"",
		"array":  "token_command = [\"pass\", \"show\", \"jenkins/token\"]",
	} {
		wantSaved := map[string]string{
			"string": "token_command = 'printenv T'",
			"array":  "token_command = ['pass', 'show', 'jenkins/token']",
		}[name]
		c, err := loadTOML(t, line+"\n")
		if err != nil {
			t.Fatal(err)
		}
		p := filepath.Join(t.TempDir(), "out.toml")
		if err := Save(p, c); err != nil {
			t.Fatal(err)
		}
		b, _ := os.ReadFile(p)
		if !strings.Contains(string(b), wantSaved) {
			t.Errorf("%s: saved file lacks %q:\n%s", name, wantSaved, b)
		}
		again, err := Load(p)
		if err != nil || !reflect.DeepEqual(again, c) {
			t.Errorf("%s: reload %+v err %v", name, again, err)
		}
	}
}

func TestTokenCommandAbsentWhenUnset(t *testing.T) {
	p := filepath.Join(t.TempDir(), "c.toml")
	if err := Save(p, &Config{JenkinsURL: "https://j.example.com"}); err != nil {
		t.Fatal(err)
	}
	b, _ := os.ReadFile(p)
	if strings.Contains(string(b), "token_command") {
		t.Fatalf("unexpected token_command:\n%s", b)
	}
}
