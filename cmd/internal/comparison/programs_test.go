package comparison

import (
	"context"
	"os"
	"path/filepath"
	"testing"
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

// stubShark returns a Shark with a sample dump, whose Java does what the script says.
func stubShark(t *testing.T, script string) (Shark, string) {
	t.Helper()
	root := t.TempDir()
	dump := filepath.Join(root, "a.hprof")
	for path, text := range map[string]string{dump: "dump", filepath.Join(root, SumsFile): "1  a.hprof\n",
		filepath.Join(root, "compare/LabelOracle.java"): "oracle"} {
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(text), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	return Shark{Root: root, Version: ReferenceShark, Answers: t.TempDir(), Java: stubProgram(t, script)}, dump
}

func TestSharkFailures(t *testing.T) {
	refusal := `printf '====\nHEAP ANALYSIS FAILED\n\n%s\n' `
	tests := []struct {
		name   string
		mode   string
		script string
		fails  bool
	}{
		{"a refusal", "analyze", refusal + "java.lang.RuntimeException", false},
		{"out of memory", "analyze", refusal + "java.lang.OutOfMemoryError", true},
		{"a stack too deep", "analyze", refusal + "java.lang.StackOverflowError", true},
		{"a jar that is missing", "analyze", refusal + "'java.lang.NoClassDefFoundError: okio/Buffer'", true},
		{"labels with a jar missing", "labels", "echo '# a.hprof'; echo java.lang.NoClassDefFoundError >&2; exit 1", true},
		{"a report that only names the error", "analyze", "echo ====; echo RESULT; echo java.lang.OutOfMemoryError", false},
		{"no start", "analyze", "echo 'Could not create the Java Virtual Machine' >&2; exit 1", true},
		{"refused labels", "labels", "echo '# a.hprof'; exit 1", false},
		{"labels out of memory", "labels", "echo '# a.hprof'; echo java.lang.OutOfMemoryError >&2; exit 1", true},
		{"half of the labels", "labels", "echo '# a.hprof'; echo 1; exit 1", true},
		{"labels not started", "labels", "exit 1", true},
		{"another exit code for labels", "labels", "echo '# a.hprof'; exit 2", true},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			shark, dump := stubShark(t, test.script)
			answer, _ := shark.Ask(context.Background(), test.mode, dump)
			if (answer.Err != nil) != test.fails {
				t.Errorf("error %v, want one: %t", answer.Err, test.fails)
			}
			kept, err := os.ReadDir(shark.Answers)
			if err != nil {
				t.Fatal(err)
			}
			if test.fails && len(kept) != 0 {
				t.Errorf("the answer of a failed run is kept: %v", kept)
			}
		})
	}
}

func TestKeptAnswers(t *testing.T) {
	shark, dump := stubShark(t, "echo new")
	name, err := shark.answerName("analyze", dump)
	if err != nil {
		t.Fatal(err)
	}
	kept := filepath.Join(shark.Answers, name)
	ask := func() (string, bool, error) {
		answer, isKept := shark.Ask(context.Background(), "analyze", dump)
		return string(answer.Output), isKept, answer.Err
	}

	if err := os.WriteFile(kept, nil, 0o644); err != nil {
		t.Fatal(err)
	}
	if output, isKept, err := ask(); output != "new\n" || isKept || err != nil {
		t.Errorf("an empty kept answer: got %q, kept %t, %v", output, isKept, err)
	}
	if output, isKept, err := ask(); output != "new\n" || !isKept || err != nil {
		t.Errorf("a kept answer: got %q, kept %t, %v", output, isKept, err)
	}
	if err := os.WriteFile(kept, []byte("====\nHEAP ANALYSIS FAILED\njava.lang.OutOfMemoryError\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, _, err := ask(); err == nil {
		t.Error("a kept answer of a run out of memory is taken")
	}
	// A link to itself cannot be read, and a new answer could still take its place.
	if err := os.Remove(kept); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(kept, kept); err != nil {
		t.Fatal(err)
	}
	if _, _, err := ask(); err == nil {
		t.Error("a kept answer that cannot be read is passed over")
	}
}

func TestHematomaRefusal(t *testing.T) {
	tests := []struct {
		name   string
		mode   string
		script string
		want   string
		fails  bool
	}{
		{"a report", "analyze", "echo a", "a\n", false},
		{"a refusal", "analyze", "echo why >&2; exit 2", refusalHeadline, false},
		{"half a report", "analyze", "echo a; exit 2", "a\n", true},
		{"a crash", "analyze", "exit 1", "", true},
		{"another crash", "analyze", "exit 3", "", true},
		{"refusal of another mode", "summary", "exit 2", "", true},
		{"refused labels", "labels", "echo '# a'; exit 1", "# a\n", false},
		{"half of the labels", "labels", "echo '# a'; echo 1; exit 1", "# a\n1\n", true},
		{"another exit code for labels", "labels", "echo '# a'; exit 2", "# a\n", true},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			stub := stubProgram(t, test.script)
			hematoma := Hematoma{Root: t.TempDir(), Command: stub, LabelProbe: stub}
			answer := hematoma.Ask(context.Background(), test.mode, "a.hprof")
			if string(answer.Output) != test.want || (answer.Err != nil) != test.fails {
				t.Errorf("got %q, %v", answer.Output, answer.Err)
			}
		})
	}
}
