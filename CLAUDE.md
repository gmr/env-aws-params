# CLAUDE.md

This file provides guidance to Claude Code (claude.ai/code) when working with code in this repository.

## What this is

`env-aws-params` is a single-binary Go CLI (package `main`, no subpackages). It reads SSM Parameter Store values under one or more path prefixes, turns them into environment variables, and runs a wrapped command with that environment. Its main use is as a Docker `ENTRYPOINT`.

## Commands

```bash
go test -race ./...                 # what CI runs
go test -run TestBuildEnvVars ./... # one test (regex on test name)
go build                            # local binary ./env-aws-params
make build                          # fmt + deps + test + cross-compile to target/
docker build -t env-aws-params .
```

- Go 1.26.12 or newer (see `go.mod`). Version is injected at build time with `-ldflags "-X main.VersionString=..."`.
- Release platforms: `linux-amd64`, `linux-arm64`, `darwin-arm64`. Keep `Makefile`, `.github/workflows/ci.yml`, and `README.md` in step when this list changes.
- Tests do not call AWS. There is no SSM mock; only pure functions (`validateArgs`, `BuildEnvVars`) have tests.

## Architecture

The flow goes through four files:

1. `main.go`: CLI definition (urfave/cli **v3**, `cmd.Run(ctx, os.Args)`). Every flag also reads an env var (`PARAMS_*`, `AWS_REGION`, `AWS_PROFILE`). `action` validates args, gets parameters, builds the env, and runs the command.
2. `ssm.go`: `SSMClient` wraps aws-sdk-go-v2. `GetParametersByPath` is recursive, decrypts, pages 10 at a time, and strips the prefix from each key.
3. `data.go`: `BuildEnvVars` applies `--sanitize` / `--strip` / `--upcase` to keys and returns sorted `KEY=value` strings.
4. `runner.go`: `RunCommand` starts the child (`exec.Command` resolves bare names against `$PATH`) and forwards HUP/INT/TERM/QUIT to the whole process group.

Behaviors that are not obvious and that tests or users depend on:

- **No prefix means no AWS call.** The command runs with the inherited environment and a warning. This lets the image run safely when `PARAMS_PREFIX` is unset.
- **Prefixes are fetched in parallel** (errgroup). The merge happens after, in flag order: later prefixes override earlier ones on key collision.
- **SSM values win over the inherited environment** because they are put first in the env slice and libc `getenv` returns the first match. Do not reorder this append.
- **Exit codes:** 1 = no command, 2 = `--sanitize` with `--strip`, 255 (`-1`) = SSM error, 128 = child failed to start, otherwise the child's own exit code.
