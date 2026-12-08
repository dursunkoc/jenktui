package main

import (
	"errors"
	"os/exec"
	"reflect"
	"strings"
	"testing"
	"time"
	"unsafe"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/dursunkoc/jenktui/internal/config"
)

// finish runs readTokenWithin with a time limit that has already passed and
// hands the callback runErr, as if the command ended with that result.
func finish(t *testing.T, runErr error) tea.Msg {
	t.Helper()
	old := execProcess
	var cb tea.ExecCallback
	execProcess = func(c *exec.Cmd, fn tea.ExecCallback) tea.Cmd {
		cb = fn
		return nil
	}
	t.Cleanup(func() { execProcess = old })
	cfg := config.Config{TokenCommand: "true"}
	readTokenWithin(cfg, time.Nanosecond)
	time.Sleep(5 * time.Millisecond)
	return cb(runErr)
}

func TestACommandThatExitedCleanlyAtTheDeadlineIsNotATimeout(t *testing.T) {
	msg := finish(t, nil)
	if s := resultText(msg); strings.Contains(s, "timed out") {
		t.Fatalf("a clean exit was reported as a timeout: %s", s)
	}
}

func TestAKilledCommandPastTheDeadlineIsATimeout(t *testing.T) {
	msg := finish(t, errors.New("signal: killed"))
	if s := resultText(msg); !strings.Contains(s, "timed out") {
		t.Fatalf("got %s", s)
	}
}

// resultText is the error text of an entry.TokenResult message, or "" when it
// carries none. The message type is private to entry, so read it by reflection.
func resultText(msg tea.Msg) string {
	v := reflect.New(reflect.TypeOf(msg)).Elem()
	v.Set(reflect.ValueOf(msg))
	f := v.FieldByName("err")
	err, _ := reflect.NewAt(f.Type(), unsafe.Pointer(f.UnsafeAddr())).Elem().Interface().(error)
	if err == nil {
		return ""
	}
	return err.Error()
}
