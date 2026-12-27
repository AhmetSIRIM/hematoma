package main

import (
	"context"
	"errors"
	"io"
	"os"
	"path/filepath"
	"testing"

	"github.com/AhmetSIRIM/hematoma/cmd/internal/comparison"
)

func TestNothingIsAskedAboutAMissingDump(t *testing.T) {
	// A blood that notes that it ran, and stops the comparison there.
	built := filepath.Join(t.TempDir(), "built")
	blood := stubProgram(t, "touch '"+built+"'; exit 1")
	if err := os.Rename(blood, filepath.Join(filepath.Dir(blood), "blood")); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", filepath.Dir(blood)+string(os.PathListSeparator)+os.Getenv("PATH"))
	t.Setenv("HEMATOMA_CACHE", t.TempDir())
	t.Setenv("HEMATOMA_ANSWERS", "")

	if status := exitStatus(context.Background(), []string{"labels"}); status != 1 {
		t.Errorf("exit status %d, want 1", status)
	}
	if _, err := os.Stat(built); !os.IsNotExist(err) {
		t.Error("the comparison went on without its dumps")
	}
}

func TestCompareAll(t *testing.T) {
	refusal := "printf '====\\nHEAP ANALYSIS FAILED\\n'"
	tests := []struct {
		name           string
		java, hematoma string
		samples, files []string
		passes         bool
	}{
		{"the same", "echo a", "echo a", []string{"a.hprof"}, []string{"b.hprof"}, true},
		{"one differs", "echo a", `case "$2" in b.hprof) echo b ;; *) echo a ;; esac`,
			[]string{"a.hprof"}, []string{"b.hprof"}, false},
		{"a refused file", refusal, "exit 2", nil, []string{"b.hprof"}, true},
		{"a refused sample", refusal, "exit 2", []string{"a.hprof"}, nil, false},
		{"nothing to compare", "echo a", "echo a", nil, nil, false},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			shark := comparison.Shark{Root: t.TempDir(), Java: stubProgram(t, test.java)}
			hematoma := comparison.Hematoma{Root: t.TempDir(), Command: stubProgram(t, test.hematoma)}
			err := compareAll(context.Background(), io.Discard, shark, hematoma, t.TempDir(),
				[]string{"analyze"}, test.samples, test.files)
			if test.passes && err != nil || !test.passes && !errors.Is(err, errNotTheSame) {
				t.Errorf("got %v", err)
			}
		})
	}
}
