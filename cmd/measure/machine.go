package main

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"regexp"
	"runtime"
	"strconv"
	"strings"
	"time"

	"github.com/AhmetSIRIM/hematoma/cmd/internal/comparison"
)

// systemLoad returns the load average of the last minute.
func systemLoad(ctx context.Context) (float64, error) {
	var text string
	var err error
	if runtime.GOOS == "darwin" {
		text, err = output(ctx, "sysctl", "-n", "vm.loadavg")
		text = strings.TrimPrefix(text, "{")
	} else {
		text, err = fileText("/proc/loadavg")
	}
	if err != nil {
		return 0, err
	}
	fields := strings.Fields(text)
	if len(fields) == 0 {
		return 0, errors.New("the system gives no load average")
	}
	return strconv.ParseFloat(fields[0], 64)
}

// checkLoad refuses a load that leaves too few cores free for the programs.
func checkLoad(load float64, anyLoad bool) error {
	limit := max(1, float64(runtime.NumCPU())/4)
	if load > limit && !anyLoad {
		return fmt.Errorf("the load of the machine is %.2f, above %.2f; close other programs or pass -any-load", load, limit)
	}
	return nil
}

// builtCommit names the commit that a build of the tree in root is made of. It refuses a tree
// with changes, which no commit stands for, unless told otherwise.
func builtCommit(ctx context.Context, root string, withChanges bool) (string, error) {
	commit, err := output(ctx, "git", "-C", root, "rev-parse", "--short", "HEAD")
	if err != nil {
		return "", err
	}
	changes, err := output(ctx, "git", "-C", root, "status", "--porcelain", "--untracked-files=normal")
	if err != nil || changes == "" {
		return commit, err
	}
	if !withChanges {
		return "", errors.New("the tree has changes that are not committed; commit them or pass -with-changes")
	}
	return commit + " with changes", nil
}

// How long the load may take to fall before a dump, and how often it is read. The average of
// a minute still holds the work that just ended.
const (
	loadWait  = 3 * time.Minute
	loadPause = 10 * time.Second
)

// waitForLoad returns when the load is low enough to measure, and an error if it stays high.
func waitForLoad(ctx context.Context, anyLoad bool) error {
	deadline := time.Now().Add(loadWait)
	for {
		load, err := systemLoad(ctx)
		if err != nil {
			return err
		}
		err = checkLoad(load, anyLoad)
		if err == nil || time.Now().After(deadline) {
			return err
		}
		fmt.Fprintf(os.Stderr, "waiting for the load to fall from %.2f\n", load)
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-time.After(loadPause):
		}
	}
}

// describe returns the line that says what the numbers were measured on.
func describe(ctx context.Context, java, root, commit string, opts options, load float64) (string, error) {
	processor, memory, system, err := machine(ctx)
	if err != nil {
		return "", err
	}
	// java prints its version to stderr.
	_, versionText, err := inPlainLocale(ctx, java, "-version")
	if err != nil {
		return "", fmt.Errorf("java -version: %w", err)
	}
	javaVersion := firstMatch(versionText, `version "([^"]*)"`, "of unknown version")
	version, err := packageVersion(root)
	if err != nil {
		return "", err
	}
	blood, err := output(ctx, "blood", "--version")
	if err != nil {
		return "", err
	}
	blood, _, _ = strings.Cut(strings.TrimPrefix(blood, "blood "), " (")
	line := fmt.Sprintf("Measured on %s (%d cores, %.0f GB), %s, Java %s: hematoma %s (commit %s, Blood %s), "+
		"Shark 3.0-alpha-9 and 2.14, %d runs each.",
		processor, runtime.NumCPU(), float64(memory)/(1<<30), system, javaVersion, version, commit, blood, opts.runs)
	if opts.anyLoad {
		line += fmt.Sprintf(" The load was %.2f at the start and was not checked.", load)
	}
	return line, nil
}

func machine(ctx context.Context) (processor string, memory int64, system string, err error) {
	if runtime.GOOS == "darwin" {
		if processor, err = output(ctx, "sysctl", "-n", "machdep.cpu.brand_string"); err != nil {
			return
		}
		var text string
		if text, err = output(ctx, "sysctl", "-n", "hw.memsize"); err != nil {
			return
		}
		if memory, err = strconv.ParseInt(text, 10, 64); err != nil {
			return
		}
		system, err = output(ctx, "sw_vers", "-productVersion")
		system = "macOS " + system
		return
	}
	var cpus, meminfo, release string
	if cpus, err = fileText("/proc/cpuinfo"); err != nil {
		return
	}
	if meminfo, err = fileText("/proc/meminfo"); err != nil {
		return
	}
	if release, err = fileText("/etc/os-release"); err != nil {
		return
	}
	processor = firstMatch(cpus, `(?m)^model name\s*:\s*(.*)$`, runtime.GOARCH+" processor")
	kilobytes, err := strconv.ParseInt(firstMatch(meminfo, `(?m)^MemTotal:\s*(\d+)`, ""), 10, 64)
	memory = kilobytes * 1024
	system = firstMatch(release, `(?m)^PRETTY_NAME="?([^"\n]*)`, "Linux")
	return
}

func packageVersion(root string) (string, error) {
	text, err := fileText(root + "/package.blood")
	if err != nil {
		return "", err
	}
	version := firstMatch(text, `(?m)^\s*version:\s*"([^"]*)"`, "")
	if version == "" {
		return "", errors.New("package.blood names no version")
	}
	return version, nil
}

func firstMatch(text, pattern, otherwise string) string {
	match := regexp.MustCompile(pattern).FindStringSubmatch(text)
	if match == nil {
		return otherwise
	}
	return match[1]
}

func fileText(path string) (string, error) {
	text, err := os.ReadFile(path)
	return string(text), err
}

// inPlainLocale runs a command whose output is read here, so that it prints the same way
// everywhere, such as numbers with a decimal point.
func inPlainLocale(ctx context.Context, name string, args ...string) (printed, complaints string, err error) {
	var outputText, errorText bytes.Buffer
	err = comparison.Run(ctx, func(command *exec.Cmd) {
		command.Env = append(os.Environ(), "LC_ALL=C")
		command.Stdout = &outputText
		command.Stderr = &errorText
	}, name, args...)
	return strings.TrimSpace(outputText.String()), errorText.String(), err
}

// output returns what a command prints, without the space around it.
func output(ctx context.Context, name string, args ...string) (string, error) {
	printed, complaints, err := inPlainLocale(ctx, name, args...)
	if err != nil {
		return "", fmt.Errorf("%s: %w: %s", name, err, complaints)
	}
	return printed, nil
}
