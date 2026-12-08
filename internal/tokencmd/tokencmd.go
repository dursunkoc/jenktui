// Package tokencmd runs the user's token_command and cleans what it prints.
// It has no UI code: the caller hands the built command to tea.ExecProcess.
package tokencmd

import (
	"bytes"
	"context"
	"errors"
	"os/exec"
	"strings"
	"time"
)

// Timeout is how long the command may run before it is killed. Callers
// build the context with it; tests pass a shorter one to Exec.
const Timeout = 2 * time.Minute

// MaxOutput is the longest token that is accepted, not counting the line
// terminators after it.
const MaxOutput = 64 * 1024

// captureLimit is how much standard output is kept: the token at the cap,
// a "\r\n" after it, and one byte more so that a longer token is noticed.
const captureLimit = MaxOutput + 3

var errType = errors.New("token_command must be a string or an array of strings")
var errBlank = errors.New("token_command must not be blank")

// Cmd is a parsed token_command: a shell line or a program with arguments.
type Cmd struct {
	line string   // string form, run through the shell
	argv []string // array form, run directly
}

// Parse accepts the TOML value of token_command: a string or an array of
// strings (as []string or []any).
func Parse(raw any) (Cmd, error) {
	switch v := raw.(type) {
	case string:
		if strings.TrimSpace(v) == "" {
			return Cmd{}, errBlank
		}
		return Cmd{line: v}, nil
	case []string:
		return fromArray(v)
	case []any:
		argv := make([]string, len(v))
		for i, e := range v {
			s, ok := e.(string)
			if !ok {
				return Cmd{}, errType
			}
			argv[i] = s
		}
		return fromArray(argv)
	}
	return Cmd{}, errType
}

func fromArray(argv []string) (Cmd, error) {
	if len(argv) == 0 || strings.TrimSpace(argv[0]) == "" {
		return Cmd{}, errBlank
	}
	return Cmd{argv: append([]string(nil), argv...)}, nil
}

// Exec builds the command for the platform. Only standard output is
// captured, into the returned Output (capped at captureLimit bytes); standard input and error are left nil
// so tea.ExecProcess gives them the terminal. The environment is inherited.
// ctx bounds the run: callers pass context.WithTimeout(ctx, Timeout).
func (c Cmd) Exec(ctx context.Context) (*exec.Cmd, *Output) {
	cmd := c.build(ctx)
	out := &Output{}
	cmd.Stdout = out
	// Do not wait forever for a grandchild that kept the pipe open.
	cmd.WaitDelay = 2 * time.Second
	return cmd, out
}

// Output collects standard output and stops growing past captureLimit bytes:
// enough for a token of MaxOutput bytes and its "\r\n", plus one byte, so
// Clean can report "printed too much".
// Writes beyond the cap are discarded but reported as written, so the child
// is never blocked on a full pipe.
type Output struct{ buf bytes.Buffer }

func (o *Output) Write(p []byte) (int, error) {
	if room := captureLimit - o.buf.Len(); room > 0 {
		o.buf.Write(p[:min(room, len(p))])
	}
	return len(p), nil
}

// Bytes returns what was captured.
func (o *Output) Bytes() []byte { return o.buf.Bytes() }

// String returns what was captured.
func (o *Output) String() string { return o.buf.String() }

// Interrupted reports whether err, from running the command, says it ended on
// an interrupt: the user's Ctrl+C reached it. On Unix that is death by SIGINT
// or the shell's exit status 130; on Windows the exit status
// STATUS_CONTROL_C_EXIT (0xC000013A).
func Interrupted(err error) bool {
	var exit *exec.ExitError
	return errors.As(err, &exit) && interrupted(exit)
}

// Clean applies the output rules and returns the token. Errors never
// contain any of the output.
func Clean(out []byte) (string, error) {
	// The cap counts the token, not the line terminators after it.
	if len(bytes.TrimRight(out, "\r\n")) > MaxOutput {
		return "", errors.New("token_command printed too much")
	}
	if bytes.IndexByte(out, 0) >= 0 {
		return "", errors.New("token_command output is not plain text; is it UTF-16?")
	}
	out = bytes.TrimPrefix(out, []byte("\xef\xbb\xbf"))
	s := strings.Trim(strings.TrimRight(string(out), "\r\n"), " \t")
	if strings.ContainsAny(s, "\r\n") {
		return "", errors.New("token_command printed more than one line")
	}
	if s == "" {
		return "", errors.New("token_command printed nothing")
	}
	return s, nil
}
