package main

import (
	"os"
	"os/exec"
	"os/signal"
	"strings"
	"syscall"

	log "github.com/sirupsen/logrus"
)

func RunCommand(command string, args []string, envVars []string) error {
	cmd := exec.Command(command, args...)

	// A nil Env makes os/exec hand the child the parent's environment, which
	// would silently defeat --pristine when there is nothing to inject.
	if envVars == nil {
		envVars = []string{}
	}
	cmd.Env = envVars
	cmd.Stdin = os.Stdin
	cmd.Stdout = os.Stdout
	cmd.Stderr = os.Stderr

	// Signals arriving before Start queue up in the channel and are forwarded
	// once the child is running.
	sigc := make(chan os.Signal, 32)
	signal.Notify(sigc)

	if err := cmd.Start(); err != nil {
		return err
	}

	log.Infof("PID %v running %s %s", cmd.Process.Pid, cmd.Path, strings.Join(args, " "))

	go func() {
		for sigv := range sigc {
			// SIGCHLD is for the wrapper itself; SIGURG is used by the Go runtime.
			if sigv == syscall.SIGCHLD || sigv == syscall.SIGURG {
				continue
			}
			sigErr := cmd.Process.Signal(sigv)
			log.WithFields(log.Fields{
				"err":    sigErr,
				"pid":    cmd.Process.Pid,
				"signal": sigv,
			}).Debug("Forwarded signal to child")
			// Catching a job-control stop removes its default action, so stop
			// the wrapper too. Otherwise the shell never sees the job stop.
			if sigv == syscall.SIGTSTP || sigv == syscall.SIGTTIN || sigv == syscall.SIGTTOU {
				_ = syscall.Kill(syscall.Getpid(), syscall.SIGSTOP)
			}
		}
	}()

	err := cmd.Wait()
	signal.Stop(sigc)
	close(sigc)
	return err
}
