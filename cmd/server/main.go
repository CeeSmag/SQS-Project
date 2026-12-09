// Command server runs the Faculty PCB Showcase Go web application for the
// Istanbul Okan University Computer Engineering Department.
package main

import (
	"context"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	// The runtime image has no zoneinfo files, so embed the zone database
	// (about 450 KB) to load displayZone.
	_ "time/tzdata"

	"github.com/okan-ceng/faculty-pcb-showcase/internal/account"
	"github.com/okan-ceng/faculty-pcb-showcase/internal/config"
	"github.com/okan-ceng/faculty-pcb-showcase/internal/handler"
	"github.com/okan-ceng/faculty-pcb-showcase/internal/server"
	"github.com/okan-ceng/faculty-pcb-showcase/internal/service"
	"github.com/okan-ceng/faculty-pcb-showcase/internal/store/memory"
	"github.com/okan-ceng/faculty-pcb-showcase/internal/store/postgres"
	"github.com/okan-ceng/faculty-pcb-showcase/internal/tracker"
	"github.com/okan-ceng/faculty-pcb-showcase/web"
)

// displayZone is the time zone tracker pages show times in: the department
// and its users are in Istanbul, while the container clock runs on UTC.
const displayZone = "Europe/Istanbul"

func main() {
	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGTERM, os.Interrupt)
	err := run(ctx, os.Getenv, os.Environ(), os.Stdout, nil)
	// Release the signal handler explicitly: os.Exit below would skip a defer.
	stop()

	if err != nil {
		fmt.Fprintf(os.Stderr, "server exited with error: %v\n", err)
		os.Exit(1)
	}
}

func run(
	ctx context.Context,
	getenv func(string) string,
	environ []string,
	logOut io.Writer,
	listener net.Listener,
) error {
	logger := slog.New(slog.NewJSONHandler(logOut, &slog.HandlerOptions{
		Level: slog.LevelInfo,
	}))

	cfg, err := config.LoadFromEnv(getenv, environ)
	if err != nil {
		return fmt.Errorf("loading config: %w", err)
	}

	location, err := time.LoadLocation(displayZone)
	if err != nil {
		return fmt.Errorf("loading display time zone: %w", err)
	}

	chatSvc := service.NewChatService(cfg.LLM(), nil)
	mailSvc := service.NewMailService(cfg.Mail(), nil)
	var (
		trackerStore appStore
		ready        handler.ReadinessChecker
		storeKind    = handler.StoreMemory
	)
	if databaseURL := cfg.DatabaseURL(); databaseURL != "" {
		pg, openErr := postgres.Open(ctx, databaseURL, logger)
		if openErr != nil {
			return fmt.Errorf("opening tracker database: %w", openErr)
		}
		defer pg.Close()
		trackerStore, ready, storeKind = pg, pg, handler.StorePostgres
	} else {
		logger.WarnContext(ctx, "database url unset", "effect", "tracker data is kept in memory and lost on restart")
		trackerStore = memory.New()
	}

	signIn, err := newSignIn(ctx, cfg, trackerStore, logger)
	if err != nil {
		return err
	}

	h, err := handler.New(handler.Deps{
		Assets:     web.Assets,
		Components: cfg.Components(),
		Chat:       chatSvc,
		Mail:       mailSvc,
		Auth:       signIn.sso,
		Accounts:   signIn.accounts,
		Tracker:    tracker.NewService(trackerStore),
		Ready:      ready,
		StoreKind:  storeKind,
		Location:   location,
		Logger:     logger,
	})
	if err != nil {
		return fmt.Errorf("initializing handlers: %w", err)
	}

	srv, err := server.New(server.Options{
		Addr:    cfg.Addr(),
		Assets:  web.Assets,
		Handler: h,
		Auth:    signIn.gate,
		Logger:  logger,
	})
	if err != nil {
		return fmt.Errorf("initializing server: %w", err)
	}

	ln := listener
	if ln == nil {
		var lc net.ListenConfig
		ln, err = lc.Listen(ctx, "tcp", srv.Addr)
		if err != nil {
			return fmt.Errorf("listening on %s: %w", srv.Addr, err)
		}
	}

	errCh := make(chan error, 1)
	go func() {
		logger.InfoContext(
			ctx,
			"http server starting",
			"addr", ln.Addr().String(),
			"auth_mode", cfg.AuthMode().String(),
			"llm_configured", chatSvc.IsConfigured(),
			"mail_configured", mailSvc.IsConfigured(),
			"tracker_store", storeKind,
		)
		if serveErr := srv.Serve(ln); serveErr != nil && !errors.Is(serveErr, http.ErrServerClosed) {
			errCh <- serveErr
		}
		close(errCh)
	}()

	select {
	case serveErr := <-errCh:
		if serveErr != nil {
			return fmt.Errorf("serving http: %w", serveErr)
		}
		return nil
	case <-ctx.Done():
		logger.Info("shutdown signal received", "timeout_seconds", int(server.ShutdownTimeout.Seconds()))
		shutdownCtx, cancel := context.WithTimeout(context.Background(), server.ShutdownTimeout)
		defer cancel()

		if err := srv.Shutdown(shutdownCtx); err != nil {
			return fmt.Errorf("graceful shutdown: %w", err)
		}
		logger.Info("http server stopped cleanly")
		return nil
	}
}

// appStore is what the tracker and the built-in accounts need from storage;
// the memory and PostgreSQL stores both provide it.
type appStore interface {
	tracker.Store
	account.Store
}

// signInWiring holds the active sign-in in the three shapes its consumers
// take. Fields for an inactive mode stay nil interfaces.
type signInWiring struct {
	gate     server.AuthGate
	sso      handler.AuthProvider
	accounts handler.AccountProvider
}

// newSignIn builds the sign-in chosen by AUTH_MODE.
func newSignIn(ctx context.Context, cfg *config.Config, store account.Store, logger *slog.Logger) (signInWiring, error) {
	switch cfg.AuthMode() {
	case config.AuthModeSSO:
		sso := service.NewAuthService(cfg.Auth(), nil)
		if sso.UsesEphemeralKey() {
			logger.WarnContext(
				ctx,
				"session secret unset",
				"effect", "login sessions end on restart and are not shared between replicas",
			)
		}
		return signInWiring{gate: sso, sso: sso}, nil
	case config.AuthModePassword:
		accounts, err := account.NewService(store, account.Options{})
		if err != nil {
			return signInWiring{}, fmt.Errorf("initializing accounts: %w", err)
		}
		password := service.NewPasswordAuth(accounts, logger)
		return signInWiring{gate: password, accounts: password}, nil
	default:
		logger.WarnContext(ctx, "sign-in off", "effect", "every visitor acts as the local user")
		return signInWiring{}, nil
	}
}
