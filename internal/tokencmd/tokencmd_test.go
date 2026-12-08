package tokencmd

import (
	"context"
	"fmt"
	"os"
	"strconv"
	"strings"
	"testing"
	"time"
)

// TestHelperProcess is not a test: the test binary runs itself as the
// command under test. Arguments after "--": "args" prints the remaining
// arguments joined by "|", "exit N" exits with N, "sleep" waits a minute.
func TestHelperProcess(t *testing.T) {
	if os.Getenv("TOKENCMD_HELPER") != "1" {
		return
	}
	args := os.Args
	for i, a := range args {
		if a == "--" {
			args = args[i+1:]
			break
		}
	}
	switch args[0] {
	case "args":
		fmt.Print(strings.Join(args[1:], "|"), "\n")
		os.Exit(0)
	case "exit":
		n, _ := strconv.Atoi(args[1])
		fmt.Print("SECRET-OUTPUT")
		os.Exit(n)
	case "interrupt":
		interruptSelf()
	case "flood":
		n, _ := strconv.Atoi(args[1])
		chunk := []byte(strings.Repeat("a", 1024))
		for i := 0; i < n; i++ {
			os.Stdout.Write(chunk)
		}
		os.Exit(0)
	case "sleep":
		time.Sleep(time.Minute)
		os.Exit(0)
	}
	os.Exit(2)
}

func helperArray(extra ...string) []any {
	raw := []any{os.Args[0], "-test.run=^TestHelperProcess$", "--"}
	for _, a := range extra {
		raw = append(raw, a)
	}
	return raw
}

func helperLine(extra string) string {
	return `"` + os.Args[0] + `" -test.run=^TestHelperProcess$ -- ` + extra
}

func run(t *testing.T, raw any, timeout time.Duration) (string, error) {
	t.Helper()
	t.Setenv("TOKENCMD_HELPER", "1")
	c, err := Parse(raw)
	if err != nil {
		t.Fatalf("Parse: %v", err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), timeout)
	defer cancel()
	cmd, out := c.Exec(ctx)
	if err := cmd.Run(); err != nil {
		return "", err
	}
	return out.String(), nil
}

func TestArrayFormKeepsArgumentsIntact(t *testing.T) {
	got, err := run(t, helperArray("args", "a b", `say "hi"`, "it's"), time.Minute)
	if err != nil {
		t.Fatal(err)
	}
	if want := `a b|say "hi"|it's` + "\n"; strings.ReplaceAll(got, "\r\n", "\n") != want {
		t.Fatalf("got %q, want %q", got, want)
	}
}

func TestStringFormRunsThroughTheShell(t *testing.T) {
	got, err := run(t, helperLine(`args "a b" c`), time.Minute)
	if err != nil {
		t.Fatal(err)
	}
	if want := "a b|c"; strings.TrimSpace(got) != want {
		t.Fatalf("got %q, want %q", got, want)
	}
}

func TestNonZeroExitNamesStatusNotOutput(t *testing.T) {
	_, err := run(t, helperArray("exit", "3"), time.Minute)
	if err == nil || err.Error() != "exit status 3" {
		t.Fatalf("got %v, want exit status 3", err)
	}
}

func TestTimeLimitKillsTheCommand(t *testing.T) {
	start := time.Now()
	_, err := run(t, helperArray("sleep"), 300*time.Millisecond)
	if err == nil {
		t.Fatal("expected failure")
	}
	if time.Since(start) > 20*time.Second {
		t.Fatal("command was not killed")
	}
}

func TestTimeLimitKillsAShellCommand(t *testing.T) {
	start := time.Now()
	_, err := run(t, helperLine("sleep"), 300*time.Millisecond)
	if err == nil {
		t.Fatal("expected failure")
	}
	if time.Since(start) > 20*time.Second {
		t.Fatal("command was not killed")
	}
}

func TestTimeoutIsTwoMinutes(t *testing.T) {
	if Timeout != 2*time.Minute {
		t.Fatalf("Timeout = %v", Timeout)
	}
}

func TestParse(t *testing.T) {
	ok := []struct {
		name string
		in   any
	}{
		{"string", "printenv X"},
		{"array of any", []any{"pass", "show", "x"}},
		{"array of strings", []string{"pass", "show", "x"}},
	}
	for _, c := range ok {
		if _, err := Parse(c.in); err != nil {
			t.Errorf("%s: %v", c.name, err)
		}
	}
	bad := []struct {
		name string
		in   any
		msg  string
	}{
		{"blank string", "  \t", "must not be blank"},
		{"empty array", []any{}, "must not be blank"},
		{"blank first", []any{" ", "x"}, "must not be blank"},
		{"number", int64(3), "must be a string or an array of strings"},
		{"table", map[string]any{"a": "b"}, "must be a string or an array of strings"},
		{"array with number", []any{"a", int64(1)}, "must be a string or an array of strings"},
		{"nil", nil, "must be a string or an array of strings"},
	}
	for _, c := range bad {
		_, err := Parse(c.in)
		if err == nil || !strings.HasPrefix(err.Error(), "token_command ") || !strings.Contains(err.Error(), c.msg) {
			t.Errorf("%s: got %v, want %q", c.name, err, c.msg)
		}
	}
}

func TestClean(t *testing.T) {
	good := []struct{ in, want string }{
		{"tok\n", "tok"},
		{"tok\r\n", "tok"},
		{"tok", "tok"},
		{"\xef\xbb\xbftok\r\n", "tok"},
		{"  \ttok \t\n", "tok"},
		{"a b", "a b"},
		{"tok\n\n", "tok"},
		{"tok\r\n\r\n\n", "tok"},
	}
	for _, c := range good {
		got, err := Clean([]byte(c.in))
		if err != nil || got != c.want {
			t.Errorf("Clean(%q) = %q, %v; want %q", c.in, got, err, c.want)
		}
	}
	big := []byte(strings.Repeat("a", 64*1024))
	if got, err := Clean(big); err != nil || len(got) != 64*1024 {
		t.Errorf("64 KiB exactly should pass: %v", err)
	}
	for _, term := range []string{"\n", "\r\n"} {
		if got, err := Clean([]byte(string(big) + term)); err != nil || len(got) != 64*1024 {
			t.Errorf("64 KiB plus %q should pass: %v", term, err)
		}
	}
	bad := []struct {
		name string
		in   []byte
		msg  string
	}{
		{"empty", nil, "token_command printed nothing"},
		{"only newline", []byte("\r\n"), "token_command printed nothing"},
		{"only BOM", []byte("\xef\xbb\xbf"), "token_command printed nothing"},
		{"two lines", []byte("secret1\nsecret2\n"), "token_command printed more than one line"},
		{"bare CR", []byte("secret1\rsecret2"), "token_command printed more than one line"},
		{"NUL", []byte("s\x00e\x00"), "token_command output is not plain text; is it UTF-16?"},
		{"too big", append(append([]byte(nil), big...), 'a'), "token_command printed too much"},
		{"too big with CRLF", append(append([]byte(nil), big...), 'a', '\r', '\n'), "token_command printed too much"},
	}
	for _, c := range bad {
		got, err := Clean(c.in)
		if err == nil || err.Error() != c.msg || got != "" {
			t.Errorf("%s: got %q, %v; want %q", c.name, got, err, c.msg)
		}
	}
}

func TestInterruptIsTold(t *testing.T) {
	_, err := run(t, helperArray("interrupt"), time.Minute)
	if err == nil || !Interrupted(err) {
		t.Fatalf("an interrupt exit must be Interrupted: %v", err)
	}
	_, err = run(t, helperArray("exit", "3"), time.Minute)
	if Interrupted(err) {
		t.Fatal("exit status 3 is not an interrupt")
	}
	if Interrupted(nil) {
		t.Fatal("nil is not an interrupt")
	}
}

func TestInterruptThroughTheShellIsTold(t *testing.T) {
	_, err := run(t, helperLine("interrupt"), time.Minute)
	if !Interrupted(err) {
		t.Fatalf("got %v", err)
	}
}

func TestCapturedOutputStopsGrowingPastTheCap(t *testing.T) {
	t.Setenv("TOKENCMD_HELPER", "1")
	c, err := Parse(helperArray("flood", "4096")) // 4 MiB
	if err != nil {
		t.Fatal(err)
	}
	cmd, out := c.Exec(context.Background())
	if err := cmd.Run(); err != nil {
		t.Fatalf("a large producer must not fail the run: %v", err)
	}
	if got := len(out.Bytes()); got != MaxOutput+3 {
		t.Fatalf("captured %d bytes, want %d", got, MaxOutput+3)
	}
	if _, err := Clean(out.Bytes()); err == nil || err.Error() != "token_command printed too much" {
		t.Fatalf("Clean: %v", err)
	}
}
