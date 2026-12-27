package comparison

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
)

// The versions of shark-cli, named as their folders in the cache.
const (
	// ReferenceShark is the version whose answers hematoma gives.
	ReferenceShark = "shark-cli-3.0-alpha-9"
	// StableShark is the release that package managers install.
	StableShark = "shark-cli-2.14"
)

// LocaleOptions make Java write a report the same way under every locale of the system, such
// as numbers with a decimal point. The language alone does not say that.
var LocaleOptions = []string{"-Dfile.encoding=UTF-8", "-Duser.language=en", "-Duser.country=US"}

// Shark asks one version of Shark about heap dumps, and keeps the answers if told to.
type Shark struct {
	Root    string
	Cache   string
	Version string
	// Answers is the folder of kept answers, or empty to keep none.
	Answers string
	// Java is the command that starts Java, or empty for the one on the PATH.
	Java string
}

// oracleOf returns the file that stands for the program that asks Shark for mode.
func oracleOf(mode string) string {
	switch mode {
	case "analyze":
		return SumsFile // shark-cli itself, which is listed there
	case "paths":
		return "compare/PathOracle.java"
	case "labels":
		return "compare/LabelOracle.java"
	default:
		return "compare/Oracle.java"
	}
}

func (s Shark) javaArgs(mode, dump string) []string {
	args := append(slices.Clone(LocaleOptions), "-cp", filepath.Join(s.Cache, s.Version, "lib")+"/*")
	switch mode {
	case "analyze":
		return append(args, "shark.MainKt", "--hprof", dump, "analyze")
	case "paths":
		return append(args, oracleOf(mode), "--visits", dump)
	case "labels":
		return append(args, oracleOf(mode), dump)
	default:
		return append(args, oracleOf(mode), mode, dump)
	}
}

// Ask returns Shark's answer for mode and dump, and whether it is a kept one.
func (s Shark) Ask(ctx context.Context, mode, dump string) (Answer, bool) {
	kept := ""
	if s.Answers != "" {
		name, err := s.answerName(mode, dump)
		if err != nil {
			return failed(err), false
		}
		kept = filepath.Join(s.Answers, name)
		output, err := os.ReadFile(kept)
		switch {
		case errors.Is(err, fs.ErrNotExist):
		case err != nil:
			return failed(err), false
		case len(output) > 0:
			if err := checkRefusal(mode, output); err != nil {
				return failed(fmt.Errorf("%s: %w", kept, err)), true
			}
			return Answer{Output: output}, true
		}
	}
	java := s.Java
	if java == "" {
		java = "java"
	}
	answer := run(ctx, s.Root, java, s.javaArgs(mode, dump)...)
	// Exit code 1 of the labels oracle means that Shark refused the dump, if the output says no more.
	if mode == "labels" && exitedWith(answer.Err, 1) && refusedAtOpening(mode, answer.Output) &&
		!javaError.Match(answer.Errors) {
		answer.Err = nil
	}
	if answer.Err == nil {
		if err := checkRefusal(mode, answer.Output); err != nil {
			return failed(err), false
		}
	}
	if answer.Err != nil {
		if len(answer.Errors) == 0 {
			answer.Errors = []byte(answer.Err.Error() + "\n")
		}
		return answer, false
	}
	if kept != "" && len(answer.Output) > 0 {
		if err := keep(kept, answer.Output); err != nil {
			return failed(err), false
		}
	}
	return answer, false
}

// javaError is an error of Java itself, such as running out of memory or a class that is not
// there. It tells that Shark is broken and nothing about the heap dump.
var javaError = regexp.MustCompile(`java\.lang\.[A-Za-z]*Error\b`)

// checkRefusal returns an error for a refusal of analyze that an error of Java caused. Shark
// reports that like any other failure.
func checkRefusal(mode string, report []byte) error {
	if mode != "analyze" || !Refused(report) {
		return nil
	}
	if found := javaError.Find(report); found != nil {
		return fmt.Errorf("Shark failed with %s", found)
	}
	return nil
}

// answerName names a kept answer after everything that it depends on.
func (s Shark) answerName(mode, dump string) (string, error) {
	dumpSum, err := checksum(dump)
	if err != nil {
		return "", err
	}
	oracle, err := os.ReadFile(filepath.Join(s.Root, oracleOf(mode)))
	if err != nil {
		return "", err
	}
	if oracleOf(mode) == SumsFile {
		oracle = withoutOtherSharks(oracle, s.Version)
	}
	oracleSum := sha256.Sum256(oracle)
	return fmt.Sprintf("%s-%s-%s-%x", mode, s.Version, dumpSum, oracleSum), nil
}

// withoutOtherSharks drops the checksums of other versions of shark-cli, which have no part in an answer.
func withoutOtherSharks(sums []byte, version string) []byte {
	var rest []string
	for _, line := range strings.SplitAfter(string(sums), "\n") {
		fields := strings.Fields(line)
		if len(fields) == 2 && strings.HasPrefix(fields[1], "shark-cli-") && fields[1] != version+".zip" {
			continue
		}
		rest = append(rest, line)
	}
	return []byte(strings.Join(rest, ""))
}

func checksum(path string) (string, error) {
	file, err := os.Open(path)
	if err != nil {
		return "", err
	}
	defer file.Close()
	sum := sha256.New()
	if _, err := io.Copy(sum, file); err != nil {
		return "", err
	}
	return hex.EncodeToString(sum.Sum(nil)), nil
}

// keep writes the answer so that a run that is stopped never leaves half of it under that name.
func keep(path string, output []byte) error {
	part := fmt.Sprintf("%s.part.%d", path, os.Getpid())
	if err := os.WriteFile(part, output, 0o644); err != nil {
		return err
	}
	return os.Rename(part, path)
}

func failed(err error) Answer {
	return Answer{Errors: []byte(err.Error() + "\n"), Err: err}
}
