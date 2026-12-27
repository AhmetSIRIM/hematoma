package comparison

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"os/exec"
	"time"
)

// No program runs without end. The limit is generous: it is there for a program that hangs, not
// for a slow one. After a program ends or is stopped, waitDelay is what a process that it left
// behind gets before its output is no longer waited for.
var (
	TimeLimit = 15 * time.Minute
	waitDelay = 10 * time.Second
)

var errTooLong = errors.New("ran too long")

// Run runs a command that is stopped when it takes longer than TimeLimit. set prepares the
// command before it starts.
func Run(ctx context.Context, set func(*exec.Cmd), name string, args ...string) error {
	limited, cancel := context.WithTimeout(ctx, TimeLimit)
	defer cancel()
	command := exec.CommandContext(limited, name, args...)
	command.WaitDelay = waitDelay
	set(command)
	err := command.Run()
	if err != nil && ctx.Err() == nil && errors.Is(limited.Err(), context.DeadlineExceeded) {
		return fmt.Errorf("%s %w, longer than %s: %w", name, errTooLong, TimeLimit, err)
	}
	return err
}

// Answer is what one program printed about a heap dump.
type Answer struct {
	Output []byte
	Errors []byte
	// Err is set when the program failed, and then Output is not an answer.
	Err error
}

// run runs a command in dir and collects what it prints.
func run(ctx context.Context, dir, name string, args ...string) Answer {
	var output, errorOutput bytes.Buffer
	err := Run(ctx, func(command *exec.Cmd) {
		command.Dir = dir
		command.Stdout = &output
		command.Stderr = &errorOutput
	}, name, args...)
	// An exit code comes with what the program printed about it. Anything else has to be said here.
	var exit *exec.ExitError
	if err != nil && (errors.Is(err, errTooLong) || !errors.As(err, &exit)) {
		return Answer{Output: output.Bytes(), Errors: append([]byte(err.Error()+"\n"), errorOutput.Bytes()...), Err: err}
	}
	return Answer{Output: output.Bytes(), Errors: errorOutput.Bytes(), Err: err}
}

// exitedWith tells whether the program ran to its end and gave this exit code.
func exitedWith(err error, code int) bool {
	var exit *exec.ExitError
	return errors.As(err, &exit) && exit.ExitCode() == code
}
