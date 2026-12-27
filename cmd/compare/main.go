// Runs hematoma and Shark on the same heap dumps and compares what they print.
//
// Usage: go run ./cmd/compare [MODE [FILE...]]
//
// Without MODE, every mode in allModes runs. FILEs are compared in addition to the downloaded
// sample dumps. Run compare/fetch.sh first.
//
// summary and leaking compare the commands of these names, and analyze compares the report with
// that of shark-cli. paths and labels compare what is behind the report in more detail, with the
// programs compare/probe and compare/label-probe.
//
// With HEMATOMA_ANSWERS set to a folder, Shark's answers are kept there and used again for the
// same dump, mode, version of Shark and program that asked it.
package main

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"os/signal"
	"path/filepath"
	"slices"
	"syscall"

	"github.com/AhmetSIRIM/hematoma/cmd/internal/comparison"
)

var allModes = []string{"summary", "leaking", "analyze", "paths", "labels"}

var errNotTheSame = errors.New("not everything is the same")

func main() {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	status := exitStatus(ctx, os.Args[1:])
	stop()
	os.Exit(status)
}

// exitStatus compares and returns 0 if all is the same, and 1 for every failure.
func exitStatus(ctx context.Context, args []string) int {
	err := compare(ctx, args)
	if err == nil {
		return 0
	}
	if !errors.Is(err, errNotTheSame) {
		fmt.Fprintln(os.Stderr, err)
	}
	return 1
}

func compare(ctx context.Context, args []string) error {
	modes := allModes
	var files []string
	if len(args) > 0 {
		modes = args[:1]
		for _, arg := range args[1:] {
			file, err := absolute(arg)
			if err != nil {
				return err
			}
			files = append(files, file)
		}
	}
	answers, err := comparison.Answers()
	if err != nil {
		return err
	}
	root, err := comparison.Root()
	if err != nil {
		return err
	}
	cache, err := comparison.Cache(root)
	if err != nil {
		return err
	}
	samples, err := comparison.Samples(root, cache)
	if err != nil {
		return err
	}
	dumps := append(samples, files...)
	// A dump that is not there would get the same refusal from both.
	if err := comparison.Readable(dumps); err != nil {
		return fmt.Errorf("%w\n(compare/fetch.sh downloads the sample dumps)", err)
	}
	out, err := os.MkdirTemp("", "compare-")
	if err != nil {
		return err
	}
	defer os.RemoveAll(out)

	programs := comparison.Hematoma{
		Root:       root,
		Command:    filepath.Join(root, "hematoma"),
		Probe:      filepath.Join(out, "probe"),
		LabelProbe: filepath.Join(out, "label-probe"),
	}
	for _, build := range [][]string{
		{"build", "-o", "hematoma"},
		{"build", "probe.main", "-o", programs.Probe},
		{"build", "label_probe.main", "-o", programs.LabelProbe},
	} {
		if err := comparison.Build(ctx, root, build...); err != nil {
			return err
		}
	}

	shark := comparison.Shark{Root: root, Cache: cache, Version: comparison.ReferenceShark, Answers: answers}
	return compareAll(ctx, os.Stdout, shark, programs, out, modes, samples, files)
}

// compareAll compares every dump in every mode, prints the last line to w, and returns
// errNotTheSame unless all of them pass.
func compareAll(ctx context.Context, w io.Writer, shark comparison.Shark, programs comparison.Hematoma,
	out string, modes, samples, files []string) error {
	var count tally
	for _, mode := range modes {
		for i, file := range append(slices.Clone(samples), files...) {
			isSample := i < len(samples)
			verdict, err := compareOne(ctx, w, shark, programs, out, mode, file, isSample)
			if err != nil {
				return err
			}
			count.add(mode, verdict, isSample)
		}
	}

	fmt.Fprintln(w, count)
	if !count.passed() {
		return errNotTheSame
	}
	return nil
}

// absolute keeps the meaning of a path when the programs run in the repository root.
func absolute(file string) (string, error) {
	dir, err := filepath.Abs(filepath.Dir(file))
	if err != nil {
		return "", err
	}
	if _, err := os.Stat(dir); err != nil {
		return "", err
	}
	return filepath.Join(dir, filepath.Base(file)), nil
}
