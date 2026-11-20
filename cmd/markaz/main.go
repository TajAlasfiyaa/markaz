// Command markaz runs the platform: the API, the WhatsApp connections and the
// background jobs, in one process for now.
//
//	markaz serve                start the server (default)
//	markaz migrate              apply database migrations and exit
//	markaz create-admin EMAIL   add a platform admin; the password comes
//	                            from MARKAZ_ADMIN_PASSWORD, kept out of
//	                            shell history
package main

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
	_ "github.com/jackc/pgx/v5/stdlib" // registers the "pgx" driver whatsmeow uses
	"go.mau.fi/whatsmeow/store/sqlstore"

	"github.com/TajAlasfiyaa/markaz/internal/account"
	"github.com/TajAlasfiyaa/markaz/internal/admin"
	"github.com/TajAlasfiyaa/markaz/internal/billing"
	"github.com/TajAlasfiyaa/markaz/internal/bot"
	"github.com/TajAlasfiyaa/markaz/internal/catalog"
	"github.com/TajAlasfiyaa/markaz/internal/config"
	"github.com/TajAlasfiyaa/markaz/internal/files"
	"github.com/TajAlasfiyaa/markaz/internal/httpapi"
	"github.com/TajAlasfiyaa/markaz/internal/jobs"
	"github.com/TajAlasfiyaa/markaz/internal/platform/db"
	"github.com/TajAlasfiyaa/markaz/internal/registrations"
	"github.com/TajAlasfiyaa/markaz/internal/schedule"
	"github.com/TajAlasfiyaa/markaz/internal/wa"
)

func main() {
	cmd := "serve"
	if len(os.Args) > 1 {
		cmd = os.Args[1]
	}
	cfg, err := config.Load(os.Getenv)
	if err != nil {
		fmt.Fprintln(os.Stderr, "config:", err)
		os.Exit(2)
	}
	log := newLogger(cfg)

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	switch cmd {
	case "serve":
		err = serve(ctx, cfg, log)
	case "migrate":
		err = migrate(ctx, cfg)
	case "create-admin":
		err = createAdmin(ctx, cfg, os.Args[2:])
	default:
		err = fmt.Errorf("unknown command %q (want serve, migrate or create-admin)", cmd)
	}
	if err != nil {
		log.Error("exit", "err", err)
		os.Exit(1)
	}
}

func newLogger(cfg config.Config) *slog.Logger {
	if cfg.IsDev() {
		return slog.New(slog.NewTextHandler(os.Stderr, &slog.HandlerOptions{Level: slog.LevelDebug}))
	}
	return slog.New(slog.NewJSONHandler(os.Stderr, nil))
}

func migrate(ctx context.Context, cfg config.Config) error {
	pool, err := db.Open(ctx, cfg.DatabaseURL)
	if err != nil {
		return err
	}
	defer pool.Close()
	return migrateAll(ctx, pool)
}

func createAdmin(ctx context.Context, cfg config.Config, args []string) error {
	if len(args) != 1 {
		return errors.New("usage: markaz create-admin EMAIL (password in MARKAZ_ADMIN_PASSWORD)")
	}
	password := os.Getenv("MARKAZ_ADMIN_PASSWORD")
	if password == "" {
		return errors.New("set MARKAZ_ADMIN_PASSWORD to the new admin's password")
	}
	pool, err := db.Open(ctx, cfg.DatabaseURL)
	if err != nil {
		return err
	}
	defer pool.Close()
	u, err := account.NewStore(pool).CreateAdmin(ctx, args[0], password)
	if err != nil {
		return err
	}
	fmt.Printf("admin %s created (id %d)\n", u.Email, u.ID)
	return nil
}

func migrateAll(ctx context.Context, pool *pgxpool.Pool) error {
	if err := db.Migrate(ctx, pool); err != nil {
		return err
	}
	return jobs.Migrate(ctx, pool)
}

func serve(ctx context.Context, cfg config.Config, log *slog.Logger) error {
	pool, err := db.Open(ctx, cfg.DatabaseURL)
	if err != nil {
		return err
	}
	defer pool.Close()
	if cfg.AutoMigrate {
		if err := migrateAll(ctx, pool); err != nil {
			return err
		}
	}

	accounts := account.NewStore(pool)
	if cfg.BootstrapAdminEmail != "" {
		u, err := accounts.CreateAdmin(ctx, cfg.BootstrapAdminEmail, cfg.BootstrapAdminPassword)
		switch {
		case err == nil:
			log.Info("bootstrap admin created", "email", u.Email, "id", u.ID)
		case errors.Is(err, account.ErrEmailTaken):
			log.Info("bootstrap admin already exists", "email", cfg.BootstrapAdminEmail)
		default:
			return fmt.Errorf("bootstrap admin: %w", err)
		}
	}
	devices := wa.NewDeviceStore(pool)
	cat := catalog.NewStore(pool)
	botStore := bot.NewStore(pool)
	regs := registrations.NewStore(pool, botStore)
	fileStore := files.NewStore(pool, cfg.FilesDir)
	scheduleStore := schedule.NewStore(pool)

	waDSN, err := db.WithSearchPath(cfg.DatabaseURL, db.WhatsmeowSchema)
	if err != nil {
		return err
	}
	container, err := sqlstore.New(ctx, "pgx", waDSN, nil)
	if err != nil {
		return fmt.Errorf("whatsmeow store: %w", err)
	}
	defer container.Close()

	registrationBot := bot.New(botStore, cat, fileStore, cfg.PublicURL, log)
	manager := wa.NewManager(cfg.WA, cfg.InstanceID, devices, container, registrationBot, log)
	jobClient, err := jobs.NewClient(pool, jobs.Deps{
		Pool: pool, Accounts: accounts, Devices: devices, Registrations: regs, Sender: manager,
		Groups: manager, Schedule: scheduleStore, Log: log,
	})
	if err != nil {
		return fmt.Errorf("jobs: %w", err)
	}
	// Wire everything before the manager starts, so no message arrives
	// while the bot cannot answer or alert.
	registrationBot.SetMessenger(manager)
	registrationBot.SetAlerter(jobs.Alerter{Client: jobClient})
	regs.SetJobs(jobClient)
	if err := manager.Start(ctx); err != nil {
		return err
	}
	defer manager.Close()

	if err := jobClient.Start(ctx); err != nil {
		return fmt.Errorf("start jobs: %w", err)
	}
	defer func() {
		stopCtx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()
		_ = jobClient.Stop(stopCtx)
	}()

	api := &httpapi.Server{Config: cfg, Accounts: accounts, Admin: admin.NewStore(pool), Billing: billing.NewStore(pool, fileStore), Schedule: scheduleStore, Groups: manager, Catalog: cat, Bot: botStore, Registrations: regs, Files: fileStore, Devices: devices, Pairer: manager, DB: pool, Log: log}
	srv := &http.Server{
		Addr:              cfg.HTTPAddr,
		Handler:           api.Handler(),
		ReadHeaderTimeout: 10 * time.Second,
		IdleTimeout:       2 * time.Minute,
		// No WriteTimeout: the pairing endpoint streams for minutes.
	}
	errc := make(chan error, 1)
	go func() {
		log.Info("listening", "addr", cfg.HTTPAddr, "env", cfg.Env)
		errc <- srv.ListenAndServe()
	}()

	select {
	case err := <-errc:
		return err
	case <-ctx.Done():
	}
	log.Info("shutting down")
	shutdownCtx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()
	if err := srv.Shutdown(shutdownCtx); err != nil && !errors.Is(err, http.ErrServerClosed) {
		return err
	}
	return nil
}
