// accountd is the Zeal Account service: account/persona API, OIDC provider,
// and single front door for the portal frontend.
package main

import (
	"context"
	"errors"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/ZealHaven/Zeal-Account/backend/account/internal/config"
	"github.com/ZealHaven/Zeal-Account/backend/account/internal/db"
	"github.com/ZealHaven/Zeal-Account/backend/account/internal/google"
	"github.com/ZealHaven/Zeal-Account/backend/account/internal/mailer"
	"github.com/ZealHaven/Zeal-Account/backend/account/internal/purge"
	"github.com/ZealHaven/Zeal-Account/backend/account/internal/repository"
	"github.com/ZealHaven/Zeal-Account/backend/account/internal/server"
	"github.com/ZealHaven/Zeal-Account/backend/account/internal/service"
)

func main() {
	log := slog.New(slog.NewJSONHandler(os.Stdout, nil))

	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer stop()

	cfg, err := config.Load()
	if err != nil {
		log.Error("config", "err", err)
		os.Exit(1)
	}

	pool, err := db.NewPostgres(ctx, cfg.DatabaseURL)
	if err != nil {
		log.Error("postgres", "err", err)
		os.Exit(1)
	}
	defer pool.Close()

	rdb, err := db.NewRedis(ctx, cfg.RedisURL)
	if err != nil {
		log.Error("redis", "err", err)
		os.Exit(1)
	}
	defer rdb.Close()

	// One deletion service is shared by the HTTP handler and the purge
	// worker so grace-period changes take effect in both places.
	deletionSvc := service.NewDeletion(repository.NewAccount(pool), cfg.DeleteGrace)
	if cfg.PurgeInterval > 0 {
		go purge.Start(ctx, log, deletionSvc, cfg.PurgeInterval)
	}

	// OIDC signing keys are bootstrapped by server.New (single wiring point).
	handler, err := server.New(server.Deps{
		FrontendURL:       cfg.FrontendURL,
		Pool:              pool,
		RDB:               rdb,
		Secure:            cfg.CookieSecure,
		Issuer:            cfg.Issuer,
		IssuerHosts:       cfg.IssuerHosts,
		KeyEncHex:         cfg.KeyEncHex,
		GlobalSecret:      cfg.GlobalSecret,
		RateLimitsEnabled: cfg.RateLimitsEnabled,
		Deletion:          deletionSvc,
		Google: google.Config{
			ClientID:     cfg.Google.ClientID,
			ClientSecret: cfg.Google.ClientSecret,
			RedirectURL:  cfg.Google.RedirectURL,
		},
		SMTP: mailer.Config{
			Host: cfg.SMTP.Host,
			Port: cfg.SMTP.Port,
			User: cfg.SMTP.User,
			Pass: cfg.SMTP.Pass,
			From: cfg.SMTP.From,
		},
		Log: log,
	})
	if err != nil {
		log.Error("server", "err", err)
		os.Exit(1)
	}

	srv := &http.Server{
		Addr:              cfg.Addr,
		Handler:           handler,
		ReadHeaderTimeout: 10 * time.Second,
	}

	go func() {
		log.Info("listening", "addr", cfg.Addr, "frontend", cfg.FrontendURL)
		if err := srv.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
			log.Error("listen", "err", err)
			os.Exit(1)
		}
	}()

	<-ctx.Done()
	log.Info("shutting down")
	shutdownCtx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	if err := srv.Shutdown(shutdownCtx); err != nil {
		log.Error("shutdown", "err", err)
	}
}
