package main

import (
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
)

// javaOptions add options to Java without anybody seeing them in the numbers.
var javaOptions = []string{"JAVA_TOOL_OPTIONS", "JDK_JAVA_OPTIONS", "_JAVA_OPTIONS"}

// threadLimits keep the measured programs from using the cores that they use by default.
var threadLimits = []string{"GOMAXPROCS", "BLOOD_THREADS"}

func checkJavaOptions() error {
	for _, name := range javaOptions {
		if os.Getenv(name) != "" {
			return fmt.Errorf("%s is set, which changes how Java runs; unset it", name)
		}
	}
	return nil
}

// measuredEnvironment is the environment of this command without the limits on threads.
func measuredEnvironment() []string {
	return slices.DeleteFunc(os.Environ(), func(variable string) bool {
		name, _, _ := strings.Cut(variable, "=")
		return slices.Contains(threadLimits, name)
	})
}

// javaCommand chooses Java as the start script of shark-cli does.
func javaCommand() (string, error) {
	home := os.Getenv("JAVA_HOME")
	if home == "" {
		java, err := exec.LookPath("java")
		if err != nil {
			return "", errors.New("JAVA_HOME is not set and there is no java on the PATH")
		}
		return java, nil
	}
	// The first of the two is where IBM's JDK on AIX has it.
	for _, path := range []string{"jre/sh/java", "bin/java"} {
		java := filepath.Join(home, path)
		if info, err := os.Stat(java); err == nil && !info.IsDir() && info.Mode()&0o111 != 0 {
			return java, nil
		}
	}
	return "", fmt.Errorf("JAVA_HOME is set to %s, which has no java", home)
}
