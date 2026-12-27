package main

import (
	"fmt"
	"slices"
	"strings"

	"github.com/AhmetSIRIM/hematoma/cmd/internal/comparison"
)

// result holds the measured runs of one program on one dump.
type result struct {
	dump    dump
	bytes   int64
	program string
	samples []sample
}

type spread struct {
	median, min, max float64
}

// spreadOf expects at least one value. Of an even number of values the median is the mean of
// the two in the middle.
func spreadOf(values []float64) spread {
	sorted := slices.Clone(values)
	slices.Sort(sorted)
	return spread{
		median: (sorted[(len(sorted)-1)/2] + sorted[len(sorted)/2]) / 2,
		min:    sorted[0],
		max:    sorted[len(sorted)-1],
	}
}

func (s spread) format(decimals int) string {
	return fmt.Sprintf("%.*f (%.*f to %.*f)", decimals, s.median, decimals, s.min, decimals, s.max)
}

func table(results []result, sharkHeap string) string {
	var text strings.Builder
	text.WriteString("| Heap dump | Size, MB | Program | Wall time, s | CPU time, s | Peak memory, MB |\n")
	text.WriteString("|---|---:|---|---:|---:|---:|\n")
	for _, r := range results {
		name := r.dump.name
		if r.dump.megabytes > 0 {
			name += " (generated)"
		}
		var wall, cpu, peak []float64
		atMost := ""
		for _, s := range r.samples {
			if s.atMost {
				atMost = "at most "
			}
			wall = append(wall, s.wall.Seconds())
			cpu = append(cpu, s.cpu.Seconds())
			peak = append(peak, float64(s.peakBytes)/1e6)
		}
		fmt.Fprintf(&text, "| %s | %.0f | %s | %s | %s | %s%s |\n", name, float64(r.bytes)/1e6, r.program,
			spreadOf(wall).format(3), spreadOf(cpu).format(3), atMost, spreadOf(peak).format(0))
	}
	heap := "its default heap size"
	if sharkHeap != "" {
		heap = "a largest heap of " + sharkHeap
	}
	fmt.Fprintf(&text, "\nEach value is the median, with the minimum and the maximum in brackets. "+
		"These are whole runs of the commands, Java with %s and %s, "+
		"and the files already in the system's cache.\n", heap, strings.Join(comparison.LocaleOptions, " "))
	return text.String()
}
