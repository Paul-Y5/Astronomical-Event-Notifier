package main

import (
	"bytes"
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/Paul-Y5/lynceus/internal/store"
	"github.com/Paul-Y5/lynceus/internal/store/sqlite"
	"github.com/Paul-Y5/lynceus/internal/watch"
)

var place = []string{"--lat", "40.64", "--lon", "-8.65", "--timezone", "Europe/Lisbon"}

// fakeNightsky makes the command use a shell script instead of nightsky.
func fakeNightsky(t *testing.T, body string) {
	t.Helper()
	path := filepath.Join(t.TempDir(), "nightsky")
	if err := os.WriteFile(path, []byte("#!/bin/sh\n"+body+"\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("LYNCEUS_NIGHTSKY", path)
}

func sample(t *testing.T, name string) string {
	t.Helper()
	path, err := filepath.Abs(filepath.Join("..", "..", "contract", "samples", name))
	if err != nil {
		t.Fatal(err)
	}
	return "cat '" + path + "'"
}

func execute(args ...string) (code int, stdout, stderr string) {
	var out, errs bytes.Buffer
	code = run(context.Background(), args, &out, &errs)
	return code, out.String(), errs.String()
}

func TestTonight(t *testing.T) {
	fakeNightsky(t, sample(t, "night.json"))
	code, out, errs := execute(append([]string{"tonight", "--offline"}, place...)...)
	if code != 0 || !strings.Contains(out, "GOOD: 7h20") || errs != "" {
		t.Errorf("code %d\n%s\n%s", code, out, errs)
	}
}

func TestTonightShowsTheGivenBortleClass(t *testing.T) {
	fakeNightsky(t, sample(t, "night.json"))
	code, out, errs := execute(append([]string{"tonight", "--offline", "--bortle", "4"}, place...)...)
	if code != 0 || !strings.Contains(out, "Bortle 4, given by you") || errs != "" {
		t.Errorf("code %d\n%s\n%s", code, out, errs)
	}
}

func TestPlanets(t *testing.T) {
	fakeNightsky(t, `case "$*" in *--planets=2027*) `+sample(t, "planets.json")+`;; *) echo "bad: $*" >&2; exit 1;; esac`)
	code, out, errs := execute("planets", "--year", "2027")
	if code != 0 || !strings.Contains(out, "Jupiter  opposition 11 Feb") {
		t.Errorf("code %d\n%s\n%s", code, out, errs)
	}
}

func TestWrongUse(t *testing.T) {
	fakeNightsky(t, "echo must not run >&2; exit 1")
	for _, args := range [][]string{
		{},
		{"dance"},
		{"tonight", "--lat", "41"},
		{"tonight", "--lat", "north", "--lon", "0", "--timezone", "UTC"},
		{"tonight", "--offline"},
		{"tonight", "--date", "tomorrow"},
		{"tonight", "extra"},
		{"tonight", "--bortle", "0"},
		{"tonight", "--bortle", "10"},
		{"tonight", "--bortle", "dark"},
		{"history", "--limit", "0"},
		{"history", "extra"},
	} {
		code, out, errs := execute(args...)
		if code != 2 || errs == "" || out != "" || strings.Contains(errs, "must not run") {
			t.Errorf("%q: code %d, stdout %q, stderr %q", args, code, out, errs)
		}
	}
}

func TestHelp(t *testing.T) {
	code, out, _ := execute("help")
	if code != 0 || !strings.Contains(out, "tonight") || !strings.Contains(out, "planets") {
		t.Errorf("code %d, %q", code, out)
	}
}

func TestNightskyFailure(t *testing.T) {
	fakeNightsky(t, "echo no location >&2; exit 1")
	for _, command := range []string{"tonight", "planets"} {
		code, out, errs := execute(command)
		if code != 1 || out != "" || !strings.Contains(errs, "no location") {
			t.Errorf("%s: code %d, stdout %q, stderr %q", command, code, out, errs)
		}
	}
}

func TestWatchStopsCleanly(t *testing.T) {
	data := t.TempDir()
	t.Setenv("XDG_DATA_HOME", data)
	t.Setenv("PATH", "/usr/bin/nowhere:/bin/nowhere")
	fakeNightsky(t, "exit 1")
	ctx, cancel := context.WithTimeout(context.Background(), 300*time.Millisecond)
	defer cancel()
	var out, errs bytes.Buffer
	if code := run(ctx, append([]string{"watch", "--offline"}, place...), &out, &errs); code != 0 {
		t.Errorf("code %d, %s", code, errs.String())
	}
	if _, err := os.Stat(filepath.Join(data, "lynceus", "lynceus.db")); err != nil {
		t.Error(err)
	}
}

func TestWatchRefusesASecondCopy(t *testing.T) {
	data := t.TempDir()
	t.Setenv("XDG_DATA_HOME", data)
	fakeNightsky(t, "exit 1")
	if err := os.MkdirAll(filepath.Join(data, "lynceus"), 0o700); err != nil {
		t.Fatal(err)
	}
	release, err := watch.Lock(filepath.Join(data, "lynceus", "lynceus.lock"))
	if err != nil {
		t.Fatal(err)
	}
	defer release()
	if code, _, errs := execute("watch"); code != 1 || !strings.Contains(errs, "already running") {
		t.Errorf("code %d, %s", code, errs)
	}
}

func TestWatchNeedsItsHistory(t *testing.T) {
	blocked := filepath.Join(t.TempDir(), "file")
	if err := os.WriteFile(blocked, nil, 0o600); err != nil {
		t.Fatal(err)
	}
	t.Setenv("XDG_DATA_HOME", blocked)
	fakeNightsky(t, "exit 1")
	if code, _, errs := execute("watch"); code != 1 || errs == "" {
		t.Errorf("code %d, %q", code, errs)
	}
}

func TestHistory(t *testing.T) {
	data := t.TempDir()
	t.Setenv("XDG_DATA_HOME", data)
	if code, out, errs := execute("history"); code != 0 || out != "No alerts yet.\n" || errs != "" {
		t.Errorf("empty: code %d, %q, %q", code, out, errs)
	}
	if err := os.MkdirAll(filepath.Join(data, "lynceus"), 0o700); err != nil {
		t.Fatal(err)
	}
	db, err := sqlite.Open(filepath.Join(data, "lynceus", "lynceus.db"))
	if err != nil {
		t.Fatal(err)
	}
	for i, title := range []string{"First", "Second"} {
		at := time.Date(2026, 12, 31, 15+i, 17, 0, 0, time.Local)
		if _, err := db.Save(context.Background(), store.Event{Timestamp: at, Title: title, Message: "details"}); err != nil {
			t.Fatal(err)
		}
	}
	if err := db.Close(); err != nil {
		t.Fatal(err)
	}
	if code, out, _ := execute("history", "--limit", "1"); code != 0 || out != "31 Dec 2026 16:17  Second: details\n" {
		t.Errorf("code %d, %q", code, out)
	}
}
