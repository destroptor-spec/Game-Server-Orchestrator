package lgsm

import (
	"context"
	"time"

	"github.com/lgsm-gui/control-plane/backend/internal/domain"
)

type CommandRequest struct {
	Host       domain.Host
	User       string
	WorkingDir string
	Command    string
	Timeout    time.Duration
}

type CommandResult struct {
	ExitCode int
	Stdout   string
	Stderr   string
	Started  time.Time
	Ended    time.Time
}

type Executor interface {
	Run(ctx context.Context, request CommandRequest) (CommandResult, error)
}

type DryRunExecutor struct{}

func (DryRunExecutor) Run(ctx context.Context, request CommandRequest) (CommandResult, error) {
	started := time.Now().UTC()
	select {
	case <-ctx.Done():
		return CommandResult{ExitCode: 124, Started: started, Ended: time.Now().UTC()}, ctx.Err()
	case <-time.After(250 * time.Millisecond):
		return CommandResult{
			ExitCode: 0,
			Stdout:   "dry-run: " + request.Command + "\n",
			Started:  started,
			Ended:    time.Now().UTC(),
		}, nil
	}
}
