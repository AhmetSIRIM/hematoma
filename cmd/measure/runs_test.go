package main

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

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

func stubDump(t *testing.T) dump {
	t.Helper()
	path := filepath.Join(t.TempDir(), "a.hprof")
	if err := os.WriteFile(path, []byte("dump"), 0o644); err != nil {
		t.Fatal(err)
	}
	return dump{name: "a", path: path}
}

// stubComparison returns two Sharks and a hematoma that answer what their scripts say.
func stubComparison(t *testing.T, first, second, ours string) ([]comparison.Shark, comparison.Hematoma) {
	t.Helper()
	sharks := []comparison.Shark{
		{Root: t.TempDir(), Version: comparison.ReferenceShark, Java: stubProgram(t, first)},
		{Root: t.TempDir(), Version: comparison.StableShark, Java: stubProgram(t, second)},
	}
	return sharks, comparison.Hematoma{Root: t.TempDir(), Command: stubProgram(t, ours)}
}

func TestCheckSameReport(t *testing.T) {
	refusal := "printf '====\\nHEAP ANALYSIS FAILED\\n'"
	tests := []struct {
		name                string
		first, second, ours string
		fails               bool
	}{
		{"the same", "echo a", "echo a", "echo a", false},
		{"the first Shark differs", "echo b", "echo a", "echo a", true},
		{"the second Shark differs", "echo a", "echo b", "echo a", true},
		{"a Shark fails", "echo a", "echo a; exit 1", "echo a", true},
		{"all refuse", refusal, refusal, "exit 2", true},
		{"all are empty", "true", "true", "true", true},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			sharks, hematoma := stubComparison(t, test.first, test.second, test.ours)
			report, err := checkSameReport(context.Background(), sharks, hematoma, stubDump(t).path)
			if (err != nil) != test.fails {
				t.Fatalf("error %v, want one: %t", err, test.fails)
			}
			if !test.fails && string(report) != "a\n" {
				t.Errorf("got the report %q", report)
			}
		})
	}
}

// loggedProgram returns a program that notes its name in the log each time it runs.
func loggedProgram(t *testing.T, name, log, script string) program {
	t.Helper()
	return program{name: name, command: []string{stubProgram(t, "echo "+name+" >>'"+log+"'; "+script)}}
}

func runsIn(t *testing.T, log string) string {
	t.Helper()
	text, err := os.ReadFile(log)
	if err != nil && !os.IsNotExist(err) {
		t.Fatal(err)
	}
	return strings.Join(strings.Fields(string(text)), " ")
}

func TestMeasureDump(t *testing.T) {
	log := filepath.Join(t.TempDir(), "log")
	programs := []program{loggedProgram(t, "x", log, "echo a"), loggedProgram(t, "y", log, "echo a")}
	results, err := measureDump(context.Background(), programs, stubDump(t), []byte("a\n"), 2)
	if err != nil {
		t.Fatal(err)
	}
	for _, r := range results {
		if len(r.samples) != 2 {
			t.Errorf("%s: %d runs are counted, want 2", r.program, len(r.samples))
		}
	}
	// A warm-up round and two measured ones, each starting with another program.
	if got, want := runsIn(t, log), "x y y x x y"; got != want {
		t.Errorf("ran %q, want %q", got, want)
	}
}

func TestMeasureDumpEndsOnBadRun(t *testing.T) {
	// The count of earlier runs tells the warm-up run apart from the measured ones.
	later := func(count, script string) string {
		return "if [ -e '" + count + "' ]; then " + script + "; else touch '" + count + "'; echo a; fi"
	}
	tests := map[string]string{
		"failed":         "echo a; exit 1",
		"empty":          "true",
		"another report": "echo b",
		"a refusal":      "printf '====\\nHEAP ANALYSIS FAILED\\n'",
	}
	for name, script := range tests {
		t.Run(name, func(t *testing.T) {
			p := program{name: "x", command: []string{stubProgram(t, later(filepath.Join(t.TempDir(), "count"), script))}}
			if _, err := measureDump(context.Background(), []program{p}, stubDump(t), []byte("a\n"), 2); err == nil {
				t.Error("the run is counted")
			}
		})
	}
}

func TestNothingIsMeasuredWithDifferingReports(t *testing.T) {
	log := filepath.Join(t.TempDir(), "log")
	programs := []program{loggedProgram(t, "x", log, "echo a")}
	// The reports about the first dump agree, and those about the second do not.
	sharks, hematoma := stubComparison(t, "echo a", "echo a",
		`case "$2" in */b.hprof) echo b ;; *) echo a ;; esac`)
	second := dump{name: "b", path: filepath.Join(t.TempDir(), "b.hprof")}
	_, err := measureDumps(context.Background(), sharks, hematoma, programs, []dump{stubDump(t), second}, 2,
		func(context.Context) error { return nil })
	if err == nil {
		t.Error("no error")
	}
	if got := runsIn(t, log); got != "" {
		t.Errorf("ran %q before every report was checked", got)
	}
}

func TestTable(t *testing.T) {
	one := []sample{{wall: 2e9, cpu: 1e9, peakBytes: 3e6}}
	results := []result{
		{dump: dump{name: "small"}, bytes: 8e6, program: "x", samples: one},
		{dump: dump{name: "large", megabytes: 1}, bytes: 9e6, program: "x", samples: one},
	}
	got := table(results, "")
	for _, want := range []string{
		"| small | 8 | x | 2.000 (2.000 to 2.000) | 1.000 (1.000 to 1.000) | 3 (3 to 3) |\n",
		"| large (generated) | 9 | x |",
		"Java with its default heap size and -Dfile.encoding=UTF-8 -Duser.language=en -Duser.country=US,",
	} {
		if !strings.Contains(got, want) {
			t.Errorf("%q is not in the table:\n%s", want, got)
		}
	}
	if got := table(results, "256m"); !strings.Contains(got, "a largest heap of 256m") {
		t.Errorf("the table does not name the heap:\n%s", got)
	}
}

func TestSharkProgramWithSmallHeap(t *testing.T) {
	cache := t.TempDir()
	script := filepath.Join(cache, comparison.StableShark, "bin", "shark-cli")
	if err := os.MkdirAll(filepath.Dir(script), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(script, []byte("CLASSPATH=$APP_HOME/lib/a.jar\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	locale := " -Dfile.encoding=UTF-8 -Duser.language=en -Duser.country=US -classpath "
	for heap, want := range map[string]string{"": "Shark 2.14: java" + locale, "256m": "Shark 2.14 (-Xmx256m): java -Xmx256m" + locale} {
		shark, err := sharkProgram("java", cache, comparison.StableShark, heap)
		if err != nil {
			t.Fatal(err)
		}
		if got := shark.name + ": " + strings.Join(shark.command, " "); !strings.HasPrefix(got, want) {
			t.Errorf("got %q, want %q...", got, want)
		}
	}
}

func TestGeneratorIsAskedToStop(t *testing.T) {
	limit := comparison.TimeLimit
	t.Cleanup(func() { comparison.TimeLimit = limit })
	comparison.TimeLimit = 500 * time.Millisecond

	root := t.TempDir()
	if err := os.MkdirAll(filepath.Join(root, "compare", "jvm-dump"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root, "compare", "JvmDump.java"), nil, 0o644); err != nil {
		t.Fatal(err)
	}
	cleaned := filepath.Join(root, "cleaned")
	java := stubProgram(t, "trap \"touch '"+cleaned+"'; exit 1\" TERM; sleep 20 >/dev/null 2>&1 & wait")
	d := dump{name: "a", megabytes: 1}
	if err := d.prepare(context.Background(), java, root, t.TempDir()); err == nil {
		t.Error("no error")
	}
	if _, err := os.Stat(cleaned); err != nil {
		t.Error("the generator got no chance to clean up:", err)
	}
}

func TestMeasuredProgramsGetNoThreadLimits(t *testing.T) {
	t.Setenv("BLOOD_THREADS", "1")
	t.Setenv("GOMAXPROCS", "1")
	p := program{name: "x", command: []string{stubProgram(t, `echo "a$BLOOD_THREADS$GOMAXPROCS"`)}}
	if _, err := p.run(context.Background(), stubDump(t).path, []byte("a\n")); err != nil {
		t.Error(err)
	}
}

func TestLoadIsCheckedBeforeEachDump(t *testing.T) {
	log := filepath.Join(t.TempDir(), "log")
	programs := []program{loggedProgram(t, "x", log, "echo a")}
	sharks, hematoma := stubComparison(t, "echo a", "echo a", "echo a")
	note := loggedProgram(t, "load", log, "echo a")
	beforeDump := func(ctx context.Context) error {
		_, err := note.run(ctx, "", []byte("a\n"))
		return err
	}
	dumps := []dump{stubDump(t), stubDump(t)}
	if _, err := measureDumps(context.Background(), sharks, hematoma, programs, dumps, 1, beforeDump); err != nil {
		t.Fatal(err)
	}
	if got, want := runsIn(t, log), "load x x load x x"; got != want {
		t.Errorf("ran %q, want %q", got, want)
	}
	high := func(context.Context) error { return errors.New("the load is high") }
	if _, err := measureDumps(context.Background(), sharks, hematoma, programs, dumps, 1, high); err == nil {
		t.Error("measured under a high load")
	}
}

func TestTableSaysAtMost(t *testing.T) {
	samples := []sample{{peakBytes: 3e6}, {peakBytes: 3e6, atMost: true}}
	got := table([]result{{dump: dump{name: "a"}, program: "x", samples: samples}}, "")
	if !strings.Contains(got, "| at most 3 (3 to 3) |") {
		t.Errorf("the table does not say that the peak is a bound:\n%s", got)
	}
}
