package comparison

import "testing"

func TestWithoutRunDetails(t *testing.T) {
	tests := []struct {
		name   string
		report string
		want   string
	}{
		{
			name: "drops what tells about the run",
			report: "METADATA\n\nClass count: 1\nStats: x\nAnalysis duration: 1 ms\nHeap dump file path: /a\n" +
				"Heap dump file: a\nHeap dump timestamp: 2\nHeap dump duration: Unknown\n====\n",
			want: "METADATA\n\nClass count: 1\n====\n",
		},
		{
			name:   "keeps such lines above the metadata",
			report: "Stats: a leak\nMETADATA\nStats: x\n",
			want:   "Stats: a leak\nMETADATA\n",
		},
		{
			name:   "keeps lines that only look alike",
			report: "METADATA\n Stats: x\nHeap dump size: 1\nStats:x\n",
			want:   "METADATA\n Stats: x\nHeap dump size: 1\nStats:x\n",
		},
		{
			name:   "keeps a missing last newline",
			report: "METADATA\nClass count: 1",
			want:   "METADATA\nClass count: 1",
		},
		{
			name:   "keeps only the headline of a refusal",
			report: "====\nHEAP ANALYSIS FAILED\n\nbecause\n",
			want:   refusalHeadline,
		},
		{
			name:   "takes a refusal only as a whole line",
			report: "====\nnot HEAP ANALYSIS FAILED\n",
			want:   "====\nnot HEAP ANALYSIS FAILED\n",
		},
		{
			name:   "takes a refusal only as the headline",
			report: "====\nHEAP ANALYSIS RESULT\nHEAP ANALYSIS FAILED\n",
			want:   "====\nHEAP ANALYSIS RESULT\nHEAP ANALYSIS FAILED\n",
		},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			if got := string(WithoutRunDetails([]byte(test.report))); got != test.want {
				t.Errorf("got %q, want %q", got, test.want)
			}
		})
	}
}

func TestWithoutOtherSharks(t *testing.T) {
	sums := "1  a.hprof\n2  shark-cli-3.0-alpha-9.zip\n3  shark-cli-2.14.zip\n"
	tests := []struct {
		version string
		want    string
	}{
		{ReferenceShark, "1  a.hprof\n2  shark-cli-3.0-alpha-9.zip\n"},
		{StableShark, "1  a.hprof\n3  shark-cli-2.14.zip\n"},
	}
	for _, test := range tests {
		if got := string(withoutOtherSharks([]byte(sums), test.version)); got != test.want {
			t.Errorf("%s: got %q, want %q", test.version, got, test.want)
		}
	}
}
