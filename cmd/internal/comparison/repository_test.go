package comparison

import (
	"os"
	"path/filepath"
	"testing"
)

func TestReadable(t *testing.T) {
	folder := t.TempDir()
	file := filepath.Join(folder, "a.hprof")
	if err := os.WriteFile(file, nil, 0o644); err != nil {
		t.Fatal(err)
	}
	if err := Readable([]string{file}); err != nil {
		t.Error(err)
	}
	for _, other := range []string{filepath.Join(folder, "missing.hprof"), folder} {
		if Readable([]string{file, other}) == nil {
			t.Errorf("%s is taken as a readable heap dump", other)
		}
	}
}
