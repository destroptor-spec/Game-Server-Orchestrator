package app

import (
	"context"
	"fmt"
	"log/slog"

	"github.com/lgsm-gui/control-plane/backend/internal/config"
	"github.com/lgsm-gui/control-plane/backend/internal/crypto"
	"github.com/lgsm-gui/control-plane/backend/internal/jobs"
	"github.com/lgsm-gui/control-plane/backend/internal/lgsm"
	"github.com/lgsm-gui/control-plane/backend/internal/notify"
	"github.com/lgsm-gui/control-plane/backend/internal/schedule"
	"github.com/lgsm-gui/control-plane/backend/internal/store"
)

type App struct {
	Config    config.Config
	Store     store.Store
	Jobs      *jobs.Runner
	Executor  lgsm.Executor
	Cipher    *crypto.Cipher
	Notify    *notify.Dispatcher
	Scheduler *schedule.Scheduler
	Logger    *slog.Logger
}

func New(ctx context.Context, cfg config.Config, logger *slog.Logger) (*App, error) {
	// Deployments that touch real secrets must not run on the dev placeholder key.
	if cfg.Storage == "postgres" || cfg.Executor == "ssh" {
		if err := crypto.RequireProductionMasterKey(cfg.AppMasterKey); err != nil {
			return nil, err
		}
	}
	cipher, err := crypto.NewCipher(cfg.AppMasterKey)
	if err != nil {
		return nil, fmt.Errorf("init secret cipher: %w", err)
	}

	var repository store.Store
	switch cfg.Storage {
	case "postgres":
		postgresStore, err := store.NewPostgresStore(ctx, cfg.DatabaseURL)
		if err != nil {
			return nil, fmt.Errorf("open postgres store: %w", err)
		}
		repository = postgresStore
	case "memory", "":
		repository = store.NewMemoryStore()
	default:
		return nil, fmt.Errorf("unsupported storage mode %q", cfg.Storage)
	}
	repository.SetRetention(cfg.JobLogRetention, cfg.AuditRetention)

	executor := newExecutor(cfg)
	if cfg.Executor == "ssh" {
		logger.Info("ssh executor enabled", "host_key_mode", cfg.SSHHostKeyMode, "known_hosts", cfg.SSHKnownHosts)
		if cfg.SSHHostKeyMode == lgsm.HostKeyModeInsecure {
			logger.Warn("ssh host key verification disabled (insecure mode); use known_hosts mode in production")
		}
	}
	dispatcher := notify.NewDispatcher(repository, cipher, logger)
	runner := jobs.NewRunnerWithConcurrency(repository, executor, logger, cfg.HostConcurrency)
	runner.SetEmitter(dispatcher)
	scheduler := schedule.NewScheduler(repository, runner, logger)
	return &App{
		Config:    cfg,
		Store:     repository,
		Jobs:      runner,
		Executor:  executor,
		Cipher:    cipher,
		Notify:    dispatcher,
		Scheduler: scheduler,
		Logger:    logger,
	}, nil
}

func (a *App) Close() {
	if a.Store != nil {
		if err := a.Store.Close(); err != nil {
			a.Logger.Warn("store close failed", "error", err)
		}
	}
}

func newExecutor(cfg config.Config) lgsm.Executor {
	if cfg.Executor == "ssh" {
		return lgsm.NewSSHExecutor(cfg.SSHTimeout, cfg.SSHKnownHosts, cfg.SSHHostKeyMode)
	}
	return lgsm.DryRunExecutor{}
}
