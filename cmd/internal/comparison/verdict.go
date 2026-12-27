package comparison

import "bytes"

// Verdict is how the two answers for one heap dump relate.
type Verdict int

// Passes tells which of them are a success.
const (
	Different Verdict = iota
	Same
	// BothRefuse is a heap dump that neither program opens.
	BothRefuse
	Empty
	SharkFailed
	HematomaFailed
)

// Judged is a verdict with the two texts that were compared.
type Judged struct {
	Verdict  Verdict
	Shark    []byte
	Hematoma []byte
}

// Passes tells whether the verdict is a success in this mode. Only the report of analyze has
// words for a refusal, so in the other modes a refused heap dump has not been compared.
func (v Verdict) Passes(mode string) bool {
	return v == Same || v == BothRefuse && mode == "analyze"
}

// Judge compares the answers for mode. A failed program or an empty answer is never a match.
func Judge(mode string, shark, hematoma Answer) Judged {
	judged := Judged{Shark: shark.Output, Hematoma: hematoma.Output}
	switch {
	case shark.Err != nil:
		judged.Verdict = SharkFailed
	case hematoma.Err != nil:
		judged.Verdict = HematomaFailed
	case len(shark.Output) == 0 || len(hematoma.Output) == 0:
		judged.Verdict = Empty
	default:
		if mode == "analyze" {
			judged.Shark = WithoutRunDetails(shark.Output)
			judged.Hematoma = WithoutRunDetails(hematoma.Output)
		}
		switch {
		case refusedAtOpening(mode, shark.Output) && refusedAtOpening(mode, hematoma.Output):
			judged.Verdict = BothRefuse
		case bytes.Equal(judged.Shark, judged.Hematoma):
			judged.Verdict = Same
		}
	}
	return judged
}
