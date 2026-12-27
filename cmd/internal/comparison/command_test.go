package comparison

import (
	"context"
	"strings"
	"testing"
	"time"
)

func TestProgramsEnd(t *testing.T) {
	limit, delay := TimeLimit, waitDelay
	t.Cleanup(func() { TimeLimit, waitDelay = limit, delay })
	TimeLimit, waitDelay = 500*time.Millisecond, 500*time.Millisecond

	tests := []struct {
		name   string
		script string
		says   string
	}{
		{"one that hangs", "exec sleep 20", "ran too long"},
		{"one that leaves its output open", "sleep 20 & exit 0", "WaitDelay"},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			start := time.Now()
			answer := run(context.Background(), t.TempDir(), stubProgram(t, test.script))
			if answer.Err == nil || !strings.Contains(string(answer.Errors), test.says) {
				t.Errorf("got %v and %q, want an error with %q", answer.Err, answer.Errors, test.says)
			}
			if took := time.Since(start); took > 10*time.Second {
				t.Errorf("waited %s", took)
			}
		})
	}
}
