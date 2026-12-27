package main

import (
	"fmt"

	"github.com/AhmetSIRIM/hematoma/cmd/internal/comparison"
)

// tally counts the verdicts of a comparison.
type tally struct {
	total, same int
	// refused counts the dumps that both refuse, where that is a success.
	refused int
}

func (t *tally) add(mode string, verdict comparison.Verdict, isSample bool) {
	t.total++
	switch {
	case verdict == comparison.Same:
		t.same++
	case verdict.Passes(mode) && !(isSample && verdict == comparison.BothRefuse):
		t.refused++
	}
}

// String is the last line of the comparison.
func (t tally) String() string {
	line := fmt.Sprintf("%d of %d the same", t.same, t.total)
	if t.refused > 0 {
		line += fmt.Sprintf(", %d refused by both", t.refused)
	}
	return line
}

// passed is false for a comparison that compared nothing.
func (t tally) passed() bool {
	return t.total > 0 && t.same+t.refused == t.total
}
