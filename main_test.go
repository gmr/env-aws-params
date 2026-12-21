package main

import (
	"context"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"testing"

	"github.com/urfave/cli/v3"
)

func TestValidateArgsNoPrefixIsValid(t *testing.T) {
	if err := validateArgs(1, false, false); err != nil {
		t.Fatalf("expected err to be nil, got %v", err)
	}
}

func TestValidateArgsMissingCommand(t *testing.T) {
	if err := validateArgs(0, false, false); err == nil {
		t.Fatalf("expected err to be set, got nil")
	}
}

func TestValidateArgsStripAndSanitize(t *testing.T) {
	if err := validateArgs(1, true, true); err == nil {
		t.Fatalf("expected err to be set, got nil")
	}
}

func TestValidateArgsValid(t *testing.T) {
	if err := validateArgs(1, false, true); err != nil {
		t.Fatalf("expected err to be nil, got %v", err)
	}
}

func TestErrorPrefix(t *testing.T) {
	testError := errors.New("foo bar")
	result := errorPrefix(testError)
	expectation := "ERROR: foo bar"
	if result != expectation {
		t.Fatalf("expected %q, got %q", expectation, result)
	}
}

func TestStartExitCode(t *testing.T) {
	script := filepath.Join(t.TempDir(), "script")
	if err := os.WriteFile(script, []byte("#!/no/such/interpreter\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		command string
		want    int
	}{
		{"no-such-command-env-aws-params", 127},
		{"/no/such/command", 127},
		{script, 126},
	} {
		err := exec.Command(tc.command).Start()
		if err == nil {
			t.Fatalf("%s: expected a start error", tc.command)
		}
		if got := startExitCode(err); got != tc.want {
			t.Errorf("%s: expected %d, got %d (%v)", tc.command, tc.want, got, err)
		}
	}
}

func TestCommandFlagsPassThrough(t *testing.T) {
	cmd := newCommand()
	var args []string
	var upcase bool
	cmd.Action = func(_ context.Context, c *cli.Command) error {
		args = c.Args().Slice()
		upcase = c.Bool("upcase")
		return nil
	}
	if err := cmd.Run(context.Background(), []string{"env-aws-params", "--upcase", "sh", "-c", "exit 7"}); err != nil {
		t.Fatalf("expected no error, got %v", err)
	}
	if want := []string{"sh", "-c", "exit 7"}; !slices.Equal(args, want) {
		t.Fatalf("expected args %q, got %q", want, args)
	}
	if !upcase {
		t.Fatalf("expected --upcase before the command to be parsed")
	}
}
