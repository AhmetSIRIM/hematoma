package comparison

import (
	"errors"
	"testing"
)

func TestJudge(t *testing.T) {
	answer := func(output string) Answer { return Answer{Output: []byte(output)} }
	broken := Answer{Output: []byte("a\n"), Err: errors.New("exit status 3")}
	tests := []struct {
		name     string
		mode     string
		shark    Answer
		hematoma Answer
		want     Verdict
	}{
		{"same", "summary", answer("a\n"), answer("a\n"), Same},
		{"different", "summary", answer("a\n"), answer("b\n"), Different},
		{"missing newline", "summary", answer("a\n"), answer("a"), Different},
		{"both empty", "summary", answer(""), answer(""), Empty},
		{"Shark empty", "analyze", answer(""), answer("a\n"), Empty},
		{"hematoma empty", "analyze", answer("a\n"), answer(""), Empty},
		{"Shark failed", "summary", broken, answer("a\n"), SharkFailed},
		{"hematoma failed", "summary", answer("a\n"), broken, HematomaFailed},
		{"both failed", "summary", broken, broken, SharkFailed},
		{"run details of a report", "analyze", answer("METADATA\nStats: 1\n"), answer("METADATA\nStats: 2\n"), Same},
		{"run details of another mode", "paths", answer("METADATA\nStats: 1\n"), answer("METADATA\nStats: 2\n"), Different},
		{"two refusals", "analyze", answer("=\nHEAP ANALYSIS FAILED\nx\n"), answer(refusalHeadline), BothRefuse},
		{"labels of a refused dump", "labels", answer("# a\n"), answer("# a\n"), BothRefuse},
		{"labels with findings", "labels", answer("# a\n1\n"), answer("# a\n1\n"), Same},
		{"labels refused by one", "labels", answer("# a\n"), answer("# a\n1\n"), Different},
		{"paths of a refused dump", "paths", answer("Heap dump: a\nFailed\n"), answer("Heap dump: a\nFailed\n"), BothRefuse},
		{"paths that found none", "paths", answer("Heap dump: a\nPaths: 0\n"), answer("Heap dump: a\nPaths: 0\n"), Same},
		{"one refusal", "analyze", answer(refusalHeadline), answer("a\n"), Different},
		{"same bytes that are no text", "analyze", answer("\xff\n"), answer("\xff\n"), Same},
		{"other bytes that are no text", "analyze", answer("\xff\n"), answer("\xfe\n"), Different},
		{"a byte and its replacement", "analyze", answer("\xff\n"), answer("\ufffd\n"), Different},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			if got := Judge(test.mode, test.shark, test.hematoma).Verdict; got != test.want {
				t.Errorf("got %d, want %d", got, test.want)
			}
		})
	}
}

func TestPasses(t *testing.T) {
	for _, mode := range []string{"summary", "leaking", "analyze", "paths", "labels"} {
		for _, verdict := range []Verdict{Different, Same, BothRefuse, Empty, SharkFailed, HematomaFailed} {
			want := verdict == Same || verdict == BothRefuse && mode == "analyze"
			if got := verdict.Passes(mode); got != want {
				t.Errorf("%s, verdict %d: got %t", mode, verdict, got)
			}
		}
	}
}
