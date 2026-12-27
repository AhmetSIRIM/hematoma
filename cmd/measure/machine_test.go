package main

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

func TestBuiltCommit(t *testing.T) {
	// The settings of whoever runs this must not decide the result.
	t.Setenv("GIT_CONFIG_GLOBAL", os.DevNull)
	t.Setenv("GIT_CONFIG_NOSYSTEM", "1")
	// These name another repository than the one in root. Git sets them for what it runs, such as
	// the command of git rebase --exec. Setenv has them restored after the test.
	for _, name := range []string{"GIT_DIR", "GIT_WORK_TREE", "GIT_INDEX_FILE"} {
		t.Setenv(name, "")
		if err := os.Unsetenv(name); err != nil {
			t.Fatal(err)
		}
	}
	root := t.TempDir()
	git := func(args ...string) {
		t.Helper()
		args = append([]string{"-C", root, "-c", "user.name=a", "-c", "user.email=a@example.com"}, args...)
		if printed, err := exec.Command("git", args...).CombinedOutput(); err != nil {
			t.Fatalf("git %v: %v\n%s", args, err, printed)
		}
	}
	git("init", "--quiet")
	git("commit", "--quiet", "--allow-empty", "--message", "first")
	// A setting that hides new files from git status.
	git("config", "status.showUntrackedFiles", "no")

	clean, err := builtCommit(context.Background(), root, false)
	if err != nil || clean == "" || strings.Contains(clean, " ") {
		t.Fatalf("a tree without changes: %q, %v", clean, err)
	}
	if err := os.WriteFile(filepath.Join(root, "new"), nil, 0o644); err != nil {
		t.Fatal(err)
	}
	if commit, err := builtCommit(context.Background(), root, false); err == nil {
		t.Errorf("a tree with a new file is taken as %q", commit)
	}
	if commit, err := builtCommit(context.Background(), root, true); err != nil || commit != clean+" with changes" {
		t.Errorf("a tree with changes on request: %q, %v", commit, err)
	}
}

func TestCheckLoad(t *testing.T) {
	limit := max(1, float64(runtime.NumCPU())/4)
	if err := checkLoad(limit, false); err != nil {
		t.Errorf("the limit itself: %v", err)
	}
	if checkLoad(limit+0.01, false) == nil {
		t.Error("a load above the limit is taken")
	}
	if err := checkLoad(limit+100, true); err != nil {
		t.Errorf("any load: %v", err)
	}
}

func TestJavaCommand(t *testing.T) {
	home := t.TempDir()
	t.Setenv("JAVA_HOME", home)
	if java, err := javaCommand(); err == nil {
		t.Errorf("a JAVA_HOME without java gives %q", java)
	}
	want := filepath.Join(home, "bin", "java")
	if err := os.MkdirAll(filepath.Dir(want), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(want, []byte("#!/bin/sh\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	if java, err := javaCommand(); java != want || err != nil {
		t.Errorf("got %q, %v, want %q", java, err, want)
	}

	onPath := t.TempDir()
	if err := os.WriteFile(filepath.Join(onPath, "java"), []byte("#!/bin/sh\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("JAVA_HOME", "")
	t.Setenv("PATH", onPath)
	if java, err := javaCommand(); java != filepath.Join(onPath, "java") || err != nil {
		t.Errorf("without JAVA_HOME: got %q, %v", java, err)
	}
}
