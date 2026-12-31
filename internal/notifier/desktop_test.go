package notifier

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/Paul-Y5/lynceus/internal/models"
)

func fakeNotifySend(t *testing.T, body string) {
	t.Helper()
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "notify-send"), []byte("#!/bin/sh\n"+body+"\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", dir+":/usr/bin:/bin")
}

func TestDesktopPassesTextAsArguments(t *testing.T) {
	out := filepath.Join(t.TempDir(), "arguments")
	t.Setenv("OUT", out)
	fakeNotifySend(t, `printf '%s\n' "$@" > "$OUT"`)
	desktop, ok := NewDesktop()
	if !ok {
		t.Fatal("notify-send not found")
	}
	if err := desktop.Send(models.Notification{Title: "-title; $(date)", Message: "at 05:42"}); err != nil {
		t.Fatal(err)
	}
	got, err := os.ReadFile(out)
	if err != nil {
		t.Fatal(err)
	}
	if want := "--app-name=Lynceus\n--\n-title; $(date)\nat 05:42\n"; string(got) != want {
		t.Errorf("arguments = %q, want %q", got, want)
	}
}

func TestDesktopReportsFailure(t *testing.T) {
	fakeNotifySend(t, "exit 1")
	desktop, _ := NewDesktop()
	if err := desktop.Send(models.Notification{Title: "a"}); err == nil {
		t.Error("expected an error")
	}
}

func TestDesktopWithoutNotifySend(t *testing.T) {
	t.Setenv("PATH", "")
	if _, ok := NewDesktop(); ok {
		t.Error("found notify-send in an empty PATH")
	}
}
