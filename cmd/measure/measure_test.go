package main

import "testing"

func TestSpreadOf(t *testing.T) {
	tests := []struct {
		name   string
		values []float64
		want   spread
	}{
		{"one value", []float64{2}, spread{median: 2, min: 2, max: 2}},
		{"odd number", []float64{3, 1, 2}, spread{median: 2, min: 1, max: 3}},
		{"even number", []float64{4, 1, 2, 3}, spread{median: 2.5, min: 1, max: 4}},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			if got := spreadOf(test.values); got != test.want {
				t.Errorf("got %+v, want %+v", got, test.want)
			}
		})
	}
}

func TestPeakBytes(t *testing.T) {
	if got := peakBytes(2048, "darwin"); got != 2048 {
		t.Errorf("darwin: got %d", got)
	}
	if got := peakBytes(2048, "linux"); got != 2048*1024 {
		t.Errorf("linux: got %d", got)
	}
}

func TestClasspathOf(t *testing.T) {
	script := "APP_HOME=x\nCLASSPATH=$APP_HOME/lib/a.jar:$APP_HOME/lib/b.jar\n    CLASSPATH=$( cygpath )\n"
	got, err := classpathOf(script, "/s")
	if err != nil || got != "/s/lib/a.jar:/s/lib/b.jar" {
		t.Errorf("got %q, %v", got, err)
	}
	if _, err := classpathOf("exec java\n", "/s"); err == nil {
		t.Error("a script without a classpath is taken")
	}
}
