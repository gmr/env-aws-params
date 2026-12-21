package main

import (
	"context"
	"errors"
	"slices"
	"testing"

	"github.com/urfave/cli/v3"
)

func TestValidateArgsNoPrefixIsValid(t *testing.T) {
	code, err := validateArgs(1, false, false)
	if code != 0 {
		t.Fatalf("expected code to be 0, got %v", code)
	}
	if err != nil {
		t.Fatalf("expected err to be nil, got %v", err)
	}
}

func TestValidateArgsMissingCommand(t *testing.T) {
	code, err := validateArgs(0, false, false)
	if code != 1 {
		t.Fatalf("expected code to be 1, got %v", code)
	}
	if err == nil {
		t.Fatalf("expected err to be set, got nil")
	}
}

func TestValidateArgsStripAndSanitize(t *testing.T) {
	code, err := validateArgs(1, true, true)
	if code != 2 {
		t.Fatalf("expected code to be 2, got %v", code)
	}
	if err == nil {
		t.Fatalf("expected err to be set, got nil")
	}
}

func TestValidateArgsValid(t *testing.T) {
	code, err := validateArgs(1, false, true)
	if code != 0 {
		t.Fatalf("expected code to be 0, got %v", code)
	}
	if err != nil {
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
