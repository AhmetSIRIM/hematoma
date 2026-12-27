// Measures hematoma analyze against shark-cli analyze and prints a Markdown table.
//
// Usage: go run ./cmd/measure [-runs N] [-any-load] [-with-changes] [-shark-heap SIZE] [DUMP...]
//
// Without DUMP, every dump in allDumps is measured. Run compare/fetch.sh 2.14 first.
// HEMATOMA_CACHE and HEMATOMA_ANSWERS mean the same as for cmd/compare. Java is chosen as the
// start script of shark-cli chooses it. The measured programs get no GOMAXPROCS or BLOOD_THREADS.
package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"os"
	"os/signal"
	"path/filepath"
	"syscall"

	"github.com/AhmetSIRIM/hematoma/cmd/internal/comparison"
)

type options struct {
	runs        int
	anyLoad     bool
	withChanges bool
	sharkHeap   string
	dumps       []string
}

func main() {
	var opts options
	flag.IntVar(&opts.runs, "runs", 10, "measured runs of each program on each dump")
	flag.BoolVar(&opts.anyLoad, "any-load", false, "measure even when the load of the machine is high")
	flag.BoolVar(&opts.withChanges, "with-changes", false, "measure a tree with changes that are not committed")
	flag.StringVar(&opts.sharkHeap, "shark-heap", "", "largest heap of both Sharks, such as 256m, instead of Java's default")
	flag.Parse()
	opts.dumps = flag.Args()

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	if err := measure(ctx, opts); err != nil {
		fmt.Fprintln(os.Stderr, "measure:", err)
		stop()
		os.Exit(1)
	}
}

func measure(ctx context.Context, opts options) error {
	if opts.runs < 1 {
		return errors.New("-runs must be at least 1")
	}
	dumps, err := selectDumps(opts.dumps)
	if err != nil {
		return err
	}
	if err := checkJavaOptions(); err != nil {
		return err
	}
	java, err := javaCommand()
	if err != nil {
		return err
	}
	// Before anything else, because the work below raises the load itself.
	load, err := systemLoad(ctx)
	if err != nil {
		return err
	}
	if err := checkLoad(load, opts.anyLoad); err != nil {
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
	answers, err := comparison.Answers()
	if err != nil {
		return err
	}
	out, err := os.MkdirTemp("", "measure-")
	if err != nil {
		return err
	}
	defer os.RemoveAll(out)

	hematoma := comparison.Hematoma{Root: root, Command: filepath.Join(out, "hematoma")}
	programs := []program{{name: "hematoma", command: []string{hematoma.Command, "analyze"}}}
	var sharks []comparison.Shark
	for _, version := range []string{comparison.ReferenceShark, comparison.StableShark} {
		shark, err := sharkProgram(java, cache, version, opts.sharkHeap)
		if err != nil {
			return err
		}
		programs = append(programs, shark)
		sharks = append(sharks, comparison.Shark{Root: root, Cache: cache, Version: version, Answers: answers, Java: java})
	}
	commit, err := builtCommit(ctx, root, opts.withChanges)
	if err != nil {
		return err
	}
	if err := comparison.Build(ctx, root, "build", "-o", hematoma.Command); err != nil {
		return err
	}

	for i := range dumps {
		if err := dumps[i].prepare(ctx, java, root, cache); err != nil {
			return err
		}
	}
	beforeDump := func(ctx context.Context) error { return waitForLoad(ctx, opts.anyLoad) }
	results, err := measureDumps(ctx, sharks, hematoma, programs, dumps, opts.runs, beforeDump)
	if err != nil {
		return err
	}

	description, err := describe(ctx, java, root, commit, opts, load)
	if err != nil {
		return err
	}
	fmt.Print(table(results, opts.sharkHeap), "\n", description, "\n")
	return nil
}

// measureDumps checks the reports about every dump before it measures the first one, so that
// a difference shows early. It calls beforeDump ahead of the runs on each dump.
func measureDumps(ctx context.Context, sharks []comparison.Shark, hematoma comparison.Hematoma,
	programs []program, dumps []dump, runs int, beforeDump func(context.Context) error) ([]result, error) {
	reports := make([][]byte, len(dumps))
	for i, dump := range dumps {
		report, err := checkSameReport(ctx, sharks, hematoma, dump.path)
		if err != nil {
			return nil, err
		}
		reports[i] = report
	}
	var results []result
	for i, dump := range dumps {
		if err := beforeDump(ctx); err != nil {
			return nil, err
		}
		measured, err := measureDump(ctx, programs, dump, reports[i], runs)
		if err != nil {
			return nil, err
		}
		results = append(results, measured...)
	}
	return results, nil
}

// checkSameReport refuses a dump unless hematoma and each Shark report the same about it, and
// returns that report without what tells about the run.
func checkSameReport(ctx context.Context, sharks []comparison.Shark, hematoma comparison.Hematoma, dump string) ([]byte, error) {
	name := filepath.Base(dump)
	fmt.Fprintln(os.Stderr, "comparing the reports about", name)
	ours := hematoma.Ask(ctx, "analyze", dump)
	var report []byte
	for _, shark := range sharks {
		theirs, _ := shark.Ask(ctx, "analyze", dump)
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		judged := comparison.Judge("analyze", theirs, ours)
		if judged.Verdict == comparison.BothRefuse {
			return nil, fmt.Errorf("%s and hematoma refuse %s", shark.Version, name)
		}
		if judged.Verdict != comparison.Same {
			script := filepath.Join(shark.Cache, shark.Version, "bin", "shark-cli")
			return nil, fmt.Errorf("%s and hematoma do not give the same report for %s; compare the output of\n"+
				"  %s --hprof %s analyze\nwith that of\n  hematoma analyze %s\n%s%s",
				shark.Version, name, script, dump, dump, theirs.Errors, ours.Errors)
		}
		report = judged.Shark
	}
	return report, nil
}

func measureDump(ctx context.Context, programs []program, dump dump, report []byte, runs int) ([]result, error) {
	info, err := os.Stat(dump.path)
	if err != nil {
		return nil, err
	}
	results := make([]result, len(programs))
	for i, p := range programs {
		results[i] = result{dump: dump, bytes: info.Size(), program: p.name}
	}
	// Round 0 is not measured. After it the system has the files in its cache.
	for round := 0; round <= runs; round++ {
		fmt.Fprintf(os.Stderr, "%s: round %d of %d\n", dump.name, round, runs)
		// Another program goes first in each round, so that none always runs after the same one.
		for turn := range programs {
			i := (round + turn) % len(programs)
			sample, err := programs[i].run(ctx, dump.path, report)
			if err != nil {
				return nil, err
			}
			if round > 0 {
				results[i].samples = append(results[i].samples, sample)
			}
		}
	}
	return results, nil
}
