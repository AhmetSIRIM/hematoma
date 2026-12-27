package main

import (
	"bytes"
	"context"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strings"

	"github.com/AhmetSIRIM/hematoma/cmd/internal/comparison"
)

// compareOne prints to w how the two programs answer for one mode and file, and returns the
// verdict. A sample has a report, so that both refuse it is not a success. The error is set when
// the comparison itself cannot go on.
func compareOne(ctx context.Context, w io.Writer, shark comparison.Shark, hematoma comparison.Hematoma, out, mode, file string, isSample bool) (comparison.Verdict, error) {
	label := mode + " " + filepath.Base(file)
	sharkAnswer, isKept := shark.Ask(ctx, mode, file)
	note := ""
	if isKept {
		note = " (kept answer)"
	}
	var hematomaAnswer comparison.Answer
	if sharkAnswer.Err == nil {
		hematomaAnswer = hematoma.Ask(ctx, mode, file)
	}
	// An interrupted program is not a finding.
	if err := ctx.Err(); err != nil {
		return comparison.Different, err
	}

	judged := comparison.Judge(mode, sharkAnswer, hematomaAnswer)
	switch judged.Verdict {
	case comparison.SharkFailed:
		fmt.Fprintf(w, "FAILED     %s: the oracle failed\n", label)
		fmt.Fprint(w, head(sharkAnswer.Errors, 5))
	case comparison.HematomaFailed:
		fmt.Fprintf(w, "FAILED     %s: hematoma failed%s\n", label, note)
		fmt.Fprint(w, head(hematomaAnswer.Errors, 5))
	case comparison.Empty:
		fmt.Fprintf(w, "DIFFERENT  %s: empty output%s\n", label, note)
	case comparison.Same:
		fmt.Fprintf(w, "same       %s%s\n", label, note)
	case comparison.BothRefuse:
		if isSample {
			fmt.Fprintf(w, "REFUSED    %s: both refuse a sample, which has a report%s\n", label, note)
		} else if judged.Verdict.Passes(mode) {
			fmt.Fprintf(w, "same (both refuse) %s%s\n", label, note)
		} else {
			fmt.Fprintf(w, "REFUSED    %s: both refuse, so nothing is compared%s\n", label, note)
		}
		fmt.Fprint(w, head(hematomaAnswer.Errors, 5))
	default:
		fmt.Fprintf(w, "DIFFERENT  %s (< Shark, > hematoma)%s\n", label, note)
		difference, err := diff(ctx, out, judged)
		if err != nil {
			return judged.Verdict, err
		}
		fmt.Fprint(w, head(difference, 6))
	}
	return judged.Verdict, nil
}

func diff(ctx context.Context, out string, judged comparison.Judged) ([]byte, error) {
	shark := filepath.Join(out, "shark")
	hematoma := filepath.Join(out, "hematoma")
	if err := os.WriteFile(shark, judged.Shark, 0o644); err != nil {
		return nil, err
	}
	if err := os.WriteFile(hematoma, judged.Hematoma, 0o644); err != nil {
		return nil, err
	}
	var difference bytes.Buffer
	var command *exec.Cmd
	err := comparison.Run(ctx, func(c *exec.Cmd) {
		command = c
		command.Stdout = &difference
		command.Stderr = os.Stderr
	}, "diff", shark, hematoma)
	// diff exits with 1 when the files differ, which is expected here.
	if err != nil && command.ProcessState.ExitCode() != 1 {
		return nil, fmt.Errorf("diff: %w", err)
	}
	return difference.Bytes(), nil
}

// head returns the first lines of a text.
func head(text []byte, lines int) string {
	all := strings.SplitAfter(string(text), "\n")
	return strings.Join(all[:min(lines, len(all))], "")
}
