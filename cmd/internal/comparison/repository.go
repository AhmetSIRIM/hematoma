// Package comparison runs hematoma and Shark on a heap dump and tells whether they give the same answer.
package comparison

import (
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
)

// SumsFile lists the checksums of the downloads, relative to the repository root.
const SumsFile = "compare/SHA256SUMS"

// Root returns the folder with go.mod, at or above the working folder.
func Root() (string, error) {
	dir, err := os.Getwd()
	if err != nil {
		return "", err
	}
	for {
		_, err := os.Stat(filepath.Join(dir, "go.mod"))
		if err == nil {
			return dir, nil
		}
		if !errors.Is(err, fs.ErrNotExist) {
			return "", err
		}
		if filepath.Dir(dir) == dir {
			return "", errors.New("run this inside the hematoma repository")
		}
		dir = filepath.Dir(dir)
	}
}

// Cache returns the folder of the downloads, where compare/fetch.sh puts them. A relative
// HEMATOMA_CACHE starts at the repository root.
func Cache(root string) (string, error) {
	cache := os.Getenv("HEMATOMA_CACHE")
	if cache == "" {
		home, err := os.UserHomeDir()
		if err != nil {
			return "", err
		}
		return filepath.Join(home, ".cache", "hematoma"), nil
	}
	if !filepath.IsAbs(cache) {
		cache = filepath.Join(root, cache)
	}
	return cache, nil
}

// Readable returns an error unless every one of the heap dumps is a file that can be read.
func Readable(dumps []string) error {
	var unreadable []error
	for _, dump := range dumps {
		if err := readable(dump); err != nil {
			unreadable = append(unreadable, err)
		}
	}
	return errors.Join(unreadable...)
}

func readable(path string) error {
	// Stat comes first, because opening a pipe waits for a writer.
	info, err := os.Stat(path)
	if err != nil {
		return err
	}
	if !info.Mode().IsRegular() {
		return errors.New(path + " is not a file")
	}
	file, err := os.Open(path)
	if err != nil {
		return err
	}
	return file.Close()
}

// Answers returns the folder of HEMATOMA_ANSWERS, where Shark's answers are kept, and makes it.
// It is empty when the variable is not set. A relative one starts at the working folder.
func Answers() (string, error) {
	answers := os.Getenv("HEMATOMA_ANSWERS")
	if answers == "" {
		return "", nil
	}
	answers, err := filepath.Abs(answers)
	if err != nil {
		return "", err
	}
	return answers, os.MkdirAll(answers, 0o755)
}

// Samples returns the paths of the sample heap dumps, in the order SumsFile lists them.
func Samples(root, cache string) ([]string, error) {
	sums, err := os.ReadFile(filepath.Join(root, SumsFile))
	if err != nil {
		return nil, err
	}
	var samples []string
	for _, line := range strings.Split(string(sums), "\n") {
		fields := strings.Fields(line)
		if len(fields) == 2 && strings.HasSuffix(fields[1], ".hprof") {
			samples = append(samples, filepath.Join(cache, "dumps", fields[1]))
		}
	}
	if len(samples) == 0 {
		return nil, errors.New(SumsFile + " lists no heap dump")
	}
	return samples, nil
}
