package main

import (
	"bytes"
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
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
