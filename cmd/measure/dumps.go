package main

import (
	"context"
	"crypto/sha256"
	"fmt"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"syscall"

	"github.com/AhmetSIRIM/hematoma/cmd/internal/comparison"
)

// dump is a heap dump to measure with: a downloaded sample, or one that is generated here.
type dump struct {
	name string
	// megabytes is the size to generate, or 0 for a sample.
	megabytes int
	path      string
}

var allDumps = []dump{
	{name: "leak_asynctask_o"},
	{name: "large-dump"},
	{name: "generated-250mb", megabytes: 250},
	{name: "generated-1gb", megabytes: 1000},
}

// selectDumps returns the dumps of these names, or all of them without a name.
func selectDumps(names []string) ([]dump, error) {
	if len(names) == 0 {
		return slices.Clone(allDumps), nil
	}
	var selected []dump
	for _, name := range names {
		i := slices.IndexFunc(allDumps, func(d dump) bool { return d.name == name })
		if i < 0 {
			var known []string
			for _, d := range allDumps {
				known = append(known, d.name)
			}
			return nil, fmt.Errorf("unknown dump %q, known are: %s", name, strings.Join(known, ", "))
		}
		selected = append(selected, allDumps[i])
	}
	return selected, nil
}

// prepare sets the path of the dump, and generates it if it is not in the cache yet.
func (d *dump) prepare(ctx context.Context, java, root, cache string) error {
	if d.megabytes == 0 {
		d.path = filepath.Join(cache, "dumps", d.name+".hprof")
		_, err := os.Stat(d.path)
		if err != nil {
			return fmt.Errorf("%w (run compare/fetch.sh first)", err)
		}
		return nil
	}
	sum, err := generatorChecksum(root)
	if err != nil {
		return err
	}
	folder := filepath.Join(cache, "generated")
	// The checksum makes a changed generator write a new dump.
	d.path = filepath.Join(folder, fmt.Sprintf("jvm-%dmb-%s.hprof", d.megabytes, sum))
	if _, err := os.Stat(d.path); err == nil {
		return nil
	}
	if err := os.MkdirAll(folder, 0o755); err != nil {
		return err
	}
	// A run that is stopped here must not leave half a dump under the final name.
	part := filepath.Join(folder, fmt.Sprintf("part-%d.hprof", os.Getpid()))
	defer os.Remove(part)
	err = comparison.Run(ctx, func(command *exec.Cmd) {
		command.Dir = root
		command.Stdout = os.Stderr
		command.Stderr = os.Stderr
		// Asked to stop rather than killed, so that the generator can stop its app and clean up.
		command.Cancel = func() error { return command.Process.Signal(syscall.SIGTERM) }
	}, java, "compare/JvmDump.java", fmt.Sprint(d.megabytes), part)
	if err != nil {
		return fmt.Errorf("generating %s: %w", d.name, err)
	}
	return os.Rename(part, d.path)
}

// generatorChecksum sums up every source file of the generator.
func generatorChecksum(root string) (string, error) {
	sources := []string{filepath.Join(root, "compare", "JvmDump.java")}
	err := filepath.WalkDir(filepath.Join(root, "compare", "jvm-dump"), func(path string, entry fs.DirEntry, err error) error {
		if err == nil && !entry.IsDir() && strings.HasSuffix(path, ".java") {
			sources = append(sources, path)
		}
		return err
	})
	if err != nil {
		return "", err
	}
	sum := sha256.New()
	for _, source := range sources {
		text, err := os.ReadFile(source)
		if err != nil {
			return "", err
		}
		sum.Write(text)
	}
	return fmt.Sprintf("%x", sum.Sum(nil))[:8], nil
}
