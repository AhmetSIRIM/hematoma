package comparison

import (
	"context"
	"fmt"
	"os"
	"os/exec"
)

// Build runs blood in the repository root and shows what it says.
func Build(ctx context.Context, root string, args ...string) error {
	err := Run(ctx, func(command *exec.Cmd) {
		command.Dir = root
		command.Stdout = os.Stdout
		command.Stderr = os.Stderr
	}, "blood", args...)
	if err != nil {
		return fmt.Errorf("blood %v: %w", args, err)
	}
	return nil
}
