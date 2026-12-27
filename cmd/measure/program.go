package main

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"syscall"
	"time"

	"github.com/AhmetSIRIM/hematoma/cmd/internal/comparison"
)

// program is a command that analyzes the heap dump given as its argument.
type program struct {
	name    string
	command []string
	// after holds the arguments that follow the heap dump.
	after []string
}

// sample is what one run of a program took.
type sample struct {
	wall      time.Duration
	cpu       time.Duration
	peakBytes int64
	// atMost says that the peak is that of this command, which the program may have stayed under.
	atMost bool
}

// sharkProgram starts Java as the start script of shark-cli does, so that the script itself
// is not measured. heap is the largest heap that Java may use, or empty for its default.
func sharkProgram(java, cache, version, heap string) (program, error) {
	home := filepath.Join(cache, version)
	script, err := os.ReadFile(filepath.Join(home, "bin", "shark-cli"))
	if err != nil {
		return program{}, fmt.Errorf("%w (run compare/fetch.sh 2.14 first)", err)
	}
	classpath, err := classpathOf(string(script), home)
	if err != nil {
		return program{}, fmt.Errorf("%s: %w", version, err)
	}
	shark := program{
		name:    "Shark " + strings.TrimPrefix(version, "shark-cli-"),
		command: []string{java},
		after:   []string{"analyze"},
	}
	if heap != "" {
		shark.name += " (-Xmx" + heap + ")"
		shark.command = append(shark.command, "-Xmx"+heap)
	}
	shark.command = append(shark.command, comparison.LocaleOptions...)
	shark.command = append(shark.command, "-classpath", classpath, "shark.MainKt", "--hprof")
	return shark, nil
}

// classpathOf reads the classpath from a start script that Gradle wrote.
func classpathOf(script, home string) (string, error) {
	for _, line := range strings.Split(script, "\n") {
		if value, found := strings.CutPrefix(line, "CLASSPATH=$APP_HOME"); found {
			return strings.ReplaceAll("$APP_HOME"+value, "$APP_HOME", home), nil
		}
	}
	return "", errors.New("the start script sets no classpath")
}

// run analyzes the dump once. A run that does not give the expected report, apart from what
// tells about the run, is an error.
func (p program) run(ctx context.Context, dump string, expected []byte) (sample, error) {
	args := append(append(append([]string{}, p.command[1:]...), dump), p.after...)
	var command *exec.Cmd
	var output, errorOutput bytes.Buffer
	start := time.Now()
	err := comparison.Run(ctx, func(c *exec.Cmd) {
		command = c
		command.Env = measuredEnvironment()
		command.Stdout = &output
		command.Stderr = &errorOutput
	}, p.command[0], args...)
	wall := time.Since(start)
	if err == nil && !bytes.Equal(comparison.WithoutRunDetails(output.Bytes()), expected) {
		err = errors.New("it gave another report than the one that was checked")
	}
	if err != nil {
		return sample{}, fmt.Errorf("%s failed on %s: %w\n%.2000s", p.name, filepath.Base(dump), err, errorOutput.String())
	}
	usage, ok := command.ProcessState.SysUsage().(*syscall.Rusage)
	if !ok {
		return sample{}, errors.New("this system does not tell the peak memory of a process")
	}
	var own syscall.Rusage
	if err := syscall.Getrusage(syscall.RUSAGE_SELF, &own); err != nil {
		return sample{}, err
	}
	return sample{
		// On Linux a process starts with the peak of the one that started it.
		atMost:    runtime.GOOS == "linux" && usage.Maxrss <= own.Maxrss,
		wall:      wall,
		cpu:       command.ProcessState.UserTime() + command.ProcessState.SystemTime(),
		peakBytes: peakBytes(int64(usage.Maxrss), runtime.GOOS),
	}, nil
}

// peakBytes converts ru_maxrss, which macOS gives in bytes and Linux in kilobytes.
func peakBytes(maxrss int64, system string) int64 {
	if system == "darwin" {
		return maxrss
	}
	return maxrss * 1024
}
