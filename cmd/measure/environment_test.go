package main

import "testing"

func TestCheckJavaOptions(t *testing.T) {
	// The names are written out, so that one that goes missing from the list is noticed.
	names := []string{"JAVA_TOOL_OPTIONS", "JDK_JAVA_OPTIONS", "_JAVA_OPTIONS"}
	for _, name := range names {
		t.Setenv(name, "")
	}
	if err := checkJavaOptions(); err != nil {
		t.Errorf("nothing is set: %v", err)
	}
	for _, name := range names {
		t.Run(name, func(t *testing.T) {
			t.Setenv(name, "-Xmx1g")
			if checkJavaOptions() == nil {
				t.Error("the options are taken")
			}
		})
	}
}
