// Package jobs runs background work on River, a job queue stored in Postgres.
package jobs

import (
	"context"
	"fmt"
	"log/slog"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/riverqueue/river"
	"github.com/riverqueue/river/riverdriver/riverpgxv5"
	"github.com/riverqueue/river/rivermigrate"

	"github.com/TajAlasfiyaa/markaz/internal/account"
	"github.com/TajAlasfiyaa/markaz/internal/wa"
)

// messageLogAge is how long processed and sent message ids are kept.
const messageLogAge = 7 * 24 * time.Hour

// Migrate creates or upgrades River's own tables.
func Migrate(ctx context.Context, pool *pgxpool.Pool) error {
	migrator, err := rivermigrate.New(riverpgxv5.New(pool), nil)
	if err != nil {
		return err
	}
	if _, err := migrator.Migrate(ctx, rivermigrate.DirectionUp, nil); err != nil {
		return fmt.Errorf("river migrations: %w", err)
	}
	return nil
}

// Deps are what the workers need.
type Deps struct {
	Accounts *account.Store
	Devices  *wa.DeviceStore
	Log      *slog.Logger
}

// NewClient builds the River client with every worker and periodic job.
func NewClient(pool *pgxpool.Pool, deps Deps) (*river.Client[pgx.Tx], error) {
	workers := river.NewWorkers()
	river.AddWorker(workers, &CleanupWorker{deps: deps})

	return river.NewClient(riverpgxv5.New(pool), &river.Config{
		// River logs every poll at debug level; keep its output to info and up.
		Logger:  slog.New(minLevel{Handler: deps.Log.Handler(), level: slog.LevelInfo}),
		Queues:  map[string]river.QueueConfig{river.QueueDefault: {MaxWorkers: 10}},
		Workers: workers,
		PeriodicJobs: []*river.PeriodicJob{
			river.NewPeriodicJob(river.PeriodicInterval(time.Hour),
				func() (river.JobArgs, *river.InsertOpts) { return CleanupArgs{}, nil },
				&river.PeriodicJobOpts{RunOnStart: true}),
		},
	})
}

// CleanupArgs asks for expired sessions and old message ids to be deleted.
type CleanupArgs struct{}

func (CleanupArgs) Kind() string { return "cleanup" }

// CleanupWorker deletes expired sessions and old message ids.
type CleanupWorker struct {
	river.WorkerDefaults[CleanupArgs]
	deps Deps
}

func (w *CleanupWorker) Work(ctx context.Context, _ *river.Job[CleanupArgs]) error {
	sessions, err := w.deps.Accounts.DeleteExpiredSessions(ctx)
	if err != nil {
		return fmt.Errorf("delete expired sessions: %w", err)
	}
	messages, err := w.deps.Devices.PruneMessageLogs(ctx, messageLogAge)
	if err != nil {
		return fmt.Errorf("prune message logs: %w", err)
	}
	w.deps.Log.Info("cleanup done", "sessions", sessions, "message_ids", messages)
	return nil
}

// minLevel drops records below level before they reach Handler.
type minLevel struct {
	slog.Handler
	level slog.Level
}

func (h minLevel) Enabled(ctx context.Context, l slog.Level) bool {
	return l >= h.level && h.Handler.Enabled(ctx, l)
}

func (h minLevel) WithAttrs(attrs []slog.Attr) slog.Handler {
	return minLevel{Handler: h.Handler.WithAttrs(attrs), level: h.level}
}

func (h minLevel) WithGroup(name string) slog.Handler {
	return minLevel{Handler: h.Handler.WithGroup(name), level: h.level}
}
