package main

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/AhmetSIRIM/hematoma/cmd/internal/comparison"
)

// stubProgram writes a program that does what the shell script says, and returns its path.
func stubProgram(t *testing.T, script string) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), "stub")
	if err := os.WriteFile(path, []byte("#!/bin/sh\n"+script+"\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	return path
}

func TestCompareOne(t *testing.T) {
	refusal := "printf '====\\nHEAP ANALYSIS FAILED\\n'"
	tests := []struct {
		name     string
		mode     string
		java     string
		hematoma string
		isSample bool
		lines    string
		last     string
		passed   bool
	}{
		{"same", "analyze", "echo a", "echo a", true, "same       analyze a.hprof\n", "1 of 1 the same", true},
		{"both refuse a sample", "analyze", refusal, "echo why >&2; exit 2", true,
			"REFUSED    analyze a.hprof: both refuse a sample, which has a report\nwhy\n", "0 of 1 the same", false},
		{"both refuse", "analyze", refusal, "echo why >&2; exit 2", false,
			"same (both refuse) analyze a.hprof\nwhy\n", "0 of 1 the same, 1 refused by both", true},
		{"half a report", "analyze", refusal, "echo a; echo why >&2; exit 2", false,
			"FAILED     analyze a.hprof: hematoma failed\nwhy\n", "0 of 1 the same", false},
		{"both refuse paths", "paths", "printf 'Heap dump: a\\nFailed\\n'", "echo why >&2; printf 'Heap dump: a\\nFailed\\n'", false,
			"REFUSED    paths a.hprof: both refuse, so nothing is compared\nwhy\n", "0 of 1 the same", false},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			stub := stubProgram(t, test.hematoma)
			shark := comparison.Shark{Root: t.TempDir(), Java: stubProgram(t, test.java)}
			hematoma := comparison.Hematoma{Root: t.TempDir(), Command: stub, Probe: stub}
			var lines strings.Builder
			verdict, err := compareOne(context.Background(), &lines, shark, hematoma, t.TempDir(), test.mode, "a.hprof", test.isSample)
			if err != nil {
				t.Fatal(err)
			}
			var count tally
			count.add(test.mode, verdict, test.isSample)
			if lines.String() != test.lines || count.String() != test.last || count.passed() != test.passed {
				t.Errorf("got %q, %q, passed %t", lines.String(), count.String(), count.passed())
			}
		})
	}
}

func TestNothingComparedDoesNotPass(t *testing.T) {
	if (tally{}).passed() {
		t.Error("no comparison passed")
	}
}
