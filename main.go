package main

import (
	"context"
	"errors"
	"io"
	"io/fs"
	"maps"
	"os"
	"os/exec"
	"strings"
	"syscall"

	log "github.com/sirupsen/logrus"
	"github.com/urfave/cli/v3"
	"golang.org/x/sync/errgroup"
)

var VersionString = "dev"

func main() {
	// cli exits with the code of a cli.Exit error itself, so an error that
	// gets here is an unclassified env-aws-params error, for example an
	// invalid flag value from the environment.
	if err := newCommand().Run(context.Background(), os.Args); err != nil {
		log.Error(err)
		os.Exit(125)
	}
}

func newCommand() *cli.Command {
	return &cli.Command{
		Name:      "env-aws-params",
		Usage:     "Application entry-point that injects SSM Parameter Store values as Environment Variables",
		UsageText: "env-aws-params [global options] -p prefix command [command arguments]",
		Version:   VersionString,
		Flags:     cliFlags(),
		Action:    action,
		// Stop flag parsing at the wrapped command, so its own flags (sh -c) pass through.
		StopOnNthArg: new(1),
		// Flag parsing errors never reach action, so they are mapped to
		// the documented usage-error exit code here.
		OnUsageError: func(_ context.Context, _ *cli.Command, err error, _ bool) error {
			return cli.Exit(errorPrefix(err), 125)
		},
	}
}

func action(ctx context.Context, cmd *cli.Command) error {
	if cmd.Bool("debug") {
		log.SetLevel(log.DebugLevel)
	}
	if cmd.Bool("silent") {
		log.SetOutput(io.Discard)
	}

	if err := validateArgs(cmd.NArg(), cmd.Bool("sanitize"), cmd.Bool("strip")); err != nil {
		return cli.Exit(errorPrefix(err), 125)
	}

	var envVars []string
	if len(cmd.StringSlice("prefix")) > 0 {
		params, err := getParameters(ctx, cmd)
		if err != nil {
			return cli.Exit(errorPrefix(err), 125)
		}

		envVars = BuildEnvVars(
			params,
			cmd.Bool("sanitize"),
			cmd.Bool("strip"),
			cmd.Bool("upcase"))
		if err := checkReservedKeys(envVars); err != nil {
			return cli.Exit(errorPrefix(err), 125)
		}

		for _, v := range envVars {
			key, _, _ := strings.Cut(v, "=")
			log.Debugf("Setting %s", key)
		}
	} else {
		log.Warn("No prefix set; executing command without retrieving SSM parameters")
	}

	// SSM-derived values are merged last so they win over the inherited
	// environment; --pristine inherits nothing at all. See MergeEnvVars.
	environ := os.Environ()
	if cmd.Bool("pristine") {
		environ = nil
	}
	envVars = MergeEnvVars(envVars, environ)

	args := cmd.Args()
	if err := RunCommand(args.First(), args.Tail(), envVars); err != nil {
		var exitErr *exec.ExitError
		if errors.As(err, &exitErr) {
			code := exitErr.ExitCode()
			if status, ok := exitErr.Sys().(syscall.WaitStatus); ok && status.Signaled() {
				code = 128 + int(status.Signal())
			}
			return cli.Exit(errorPrefix(err), code)
		}
		return cli.Exit(errorPrefix(err), startExitCode(err))
	}
	return nil
}

// startExitCode returns 127 when the command does not exist and 126 when it
// exists but cannot start. A missing shebang interpreter also gives ENOENT,
// so the command path is examined again.
func startExitCode(err error) int {
	if errors.Is(err, exec.ErrNotFound) {
		return 127
	}
	var pathErr *fs.PathError
	if errors.As(err, &pathErr) && errors.Is(err, fs.ErrNotExist) {
		if _, statErr := os.Stat(pathErr.Path); errors.Is(statErr, fs.ErrNotExist) {
			return 127
		}
	}
	return 126
}

func cliFlags() []cli.Flag {
	return []cli.Flag{
		&cli.StringFlag{
			Name:    "aws-region",
			Usage:   "The AWS region to use for the Parameter Store API",
			Sources: cli.EnvVars("AWS_REGION"),
		},
		&cli.StringFlag{
			Name:    "profile",
			Usage:   "Optional AWS profile to use for the Parameter Store API",
			Sources: cli.EnvVars("AWS_PROFILE"),
		},
		&cli.StringSliceFlag{
			Name:    "prefix",
			Aliases: []string{"p"},
			Usage:   "Key prefix that is used to retrieve the environment variables - supports multiple use",
			Sources: cli.EnvVars("PARAMS_PREFIX"),
		},
		&cli.BoolFlag{
			Name:    "pristine",
			Usage:   "Only use values retrieved from Parameter Store, do not inherit the existing environment variables",
			Sources: cli.EnvVars("PARAMS_PRISTINE"),
		},
		&cli.BoolFlag{
			Name:    "sanitize",
			Usage:   "Replace invalid characters in keys to underscores",
			Sources: cli.EnvVars("PARAMS_SANITIZE"),
		},
		&cli.BoolFlag{
			Name:    "strip",
			Usage:   "Strip invalid characters in keys",
			Sources: cli.EnvVars("PARAMS_STRIP"),
		},
		&cli.BoolFlag{
			Name:    "upcase",
			Usage:   "Force keys to uppercase",
			Sources: cli.EnvVars("PARAMS_UPCASE"),
		},
		&cli.BoolFlag{
			Name:    "debug",
			Usage:   "Log additional debugging information",
			Sources: cli.EnvVars("PARAMS_DEBUG"),
		},
		&cli.BoolFlag{
			Name:    "silent",
			Usage:   "Silence all logs",
			Sources: cli.EnvVars("PARAMS_SILENT"),
		},
	}
}

func errorPrefix(err error) string {
	return "ERROR: " + err.Error()
}

func getParameters(ctx context.Context, cmd *cli.Command) (map[string]string, error) {
	client, err := NewSSMClient(ctx, cmd.String("aws-region"), cmd.String("profile"))
	if err != nil {
		return nil, err
	}

	prefixes := cmd.StringSlice("prefix")
	results := make([]map[string]string, len(prefixes))

	g, gctx := errgroup.WithContext(ctx)
	for i, path := range prefixes {
		g.Go(func() error {
			m, err := client.GetParametersByPath(gctx, path)
			if err != nil {
				return err
			}
			results[i] = m
			return nil
		})
	}
	if err := g.Wait(); err != nil {
		return nil, err
	}

	// Later prefixes override earlier ones when keys collide.
	values := make(map[string]string)
	for _, m := range results {
		maps.Copy(values, m)
	}
	return values, nil
}

func validateArgs(nargs int, sanitize, strip bool) error {
	if nargs == 0 {
		return errors.New("command not specified")
	}

	if sanitize && strip {
		return errors.New("--sanitize and --strip are mutually exclusive behaviors")
	}

	return nil
}
