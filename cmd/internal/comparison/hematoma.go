package comparison

import "context"

// Hematoma holds the programs that answer for hematoma.
type Hematoma struct {
	Root       string
	Command    string
	Probe      string
	LabelProbe string
}

// Ask returns hematoma's answer for mode and dump.
func (h Hematoma) Ask(ctx context.Context, mode, dump string) Answer {
	switch mode {
	case "analyze":
		answer := run(ctx, h.Root, h.Command, mode, dump)
		// Exit code 2 without output means that hematoma refused the dump, which Shark says in
		// words. With output, it failed in the middle of a report.
		if exitedWith(answer.Err, 2) && len(answer.Output) == 0 {
			answer.Output = []byte(refusalHeadline)
			answer.Err = nil
		}
		return answer
	case "paths":
		return run(ctx, h.Root, h.Probe, "--visits", dump)
	case "labels":
		answer := run(ctx, h.Root, h.LabelProbe, dump)
		if exitedWith(answer.Err, 1) && refusedAtOpening(mode, answer.Output) {
			answer.Err = nil
		}
		return answer
	default:
		return run(ctx, h.Root, h.Command, mode, dump)
	}
}
