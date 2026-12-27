package comparison

import (
	"regexp"
	"strings"
)

// Shark's headline of a report about a heap dump that could not be analyzed is its second line.
// The same words further down are not a headline: a name in a heap dump can hold them.
const (
	refused         = "HEAP ANALYSIS FAILED"
	refusalHeadline = "====================================\n" + refused + "\n"
)

var runDetail = regexp.MustCompile(`^(Stats|Analysis duration): |^Heap dump (file path|timestamp|duration|file): `)

// Refused tells whether the report says that the heap dump was not analyzed.
func Refused(report []byte) bool {
	lines := strings.SplitN(string(report), "\n", 3)
	return len(lines) > 1 && lines[1] == refused
}

// refusedAtOpening tells whether the output of mode says only that the heap dump was not read:
// the report of a refusal, or the line that names the dump with nothing found after it.
func refusedAtOpening(mode string, output []byte) bool {
	text := string(output)
	switch mode {
	case "analyze":
		return Refused(output)
	case "paths":
		name, rest, _ := strings.Cut(text, "\n")
		return strings.HasPrefix(name, "Heap dump: ") && rest == "Failed\n"
	case "labels":
		name, rest, _ := strings.Cut(text, "\n")
		return strings.HasPrefix(name, "# ") && rest == ""
	default:
		return false
	}
}

// WithoutRunDetails removes the lines from a report that tell about the run and not about the
// heap dump. Of a refusal only the headline stays, because the two programs give different
// reasons.
func WithoutRunDetails(report []byte) []byte {
	if Refused(report) {
		return []byte(refusalHeadline)
	}
	var rest strings.Builder
	isMetadata := false
	for _, line := range strings.SplitAfter(string(report), "\n") {
		text := strings.TrimSuffix(line, "\n")
		isMetadata = isMetadata || text == "METADATA"
		if isMetadata && runDetail.MatchString(text) {
			continue
		}
		rest.WriteString(line)
	}
	return []byte(rest.String())
}
