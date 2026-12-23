// SPDX-FileCopyrightText: 2026 lasse tech, Lars Gossard
// SPDX-License-Identifier: AGPL-3.0-or-later

// Command palaverd is the Palaver app server.
//
// Usage:
//
//	palaverd [-env FILE] <command> [flags]
//
//	palaverd serve              run the HTTP API (applies migrations first)
//	palaverd migrate            apply database migrations and exit
//	palaverd invite [flags]     create an invite code on the command line
//	                            (-bot: for a bot account)
//	palaverd grant <user> <role> give an account a role
//	palaverd owner <username>   make this account the server's owner (Dogan)
//	palaverd profile [flags]    set the server's -name and/or -subtitle;
//	                            without flags print both
//	palaverd doctor             check the installation read-only
//	palaverd version            print the version
//
// Configuration comes from the environment. -env FILE loads a systemd
// EnvironmentFile first (KEY=VALUE lines, "#"/";" comments, blank lines,
// optional quotes); variables already set in the environment win, so one
// value can be overridden for a single run.
//
//	PALAVER_DATABASE_URL  PostgreSQL connection string (required)
//	PALAVER_LISTEN        listen address (default 127.0.0.1:8080)
//	PALAVER_LIVEKIT_URL         LiveKit URL handed to clients (wss://…)
//	PALAVER_LIVEKIT_API_URL     LiveKit server API for palaverd itself
//	                            (default: PALAVER_LIVEKIT_URL as http(s))
//	PALAVER_LIVEKIT_API_KEY     LiveKit API key
//	PALAVER_LIVEKIT_API_SECRET  LiveKit API secret
//	PALAVER_CTL, PALAVER_UNIT,  the command, systemd unit and environment file
//	PALAVER_ENV_FILE            doctor names in its hints (default: sudo -u
//	                            palaver /opt/palaver/bin/palaverd -env
//	                            /opt/palaver/etc/palaverd.env, palaverd,
//	                            /opt/palaver/etc/palaverd.env; INSTALL.md)
//	PALAVER_LIVEKIT_ROOM_PREFIX LiveKit room name prefix (a-z, 0-9, "-";
//	                            default empty)
//	PALAVER_OPEN_REGISTRATION   "true": sign-up without invite, admin approval
//	                            (default false)
//	PALAVER_TRUSTED_PROXIES     comma-separated addresses or CIDR prefixes of
//	                            reverse proxies for X-Forwarded-For (default:
//	                            localhost)
//	PALAVER_AUDIT_DAYS          audit log retention in days (default 14)
//	PALAVER_PENDING_DAYS        delete accounts no admin let in after this many
//	                            days (default: never)
//	PALAVER_ATTACHMENTS_MEMBER_MB  storage for one member's files in MiB
//	                            (default 1024)
//	PALAVER_ATTACHMENTS_SERVER_MB  storage for all files in MiB (default 10240)
//	PALAVER_IMPRINT_URL         https address of the server's legal notice, linked
//	                            at sign-in (default: the one of palaver.social)
//	PALAVER_PUBLIC_URL          public address for Dogan (default: the address
//	                            the owner's client used)
//	PALAVER_WEB_URL             web client address if not the root (same host)
//	PALAVER_DOGAN_URL           Dogan URL (docs/dogan.md); default
//	                            https://www.lasse-tech.de/dogan, "off" disables
//	PALAVER_DOGAN_ENROLL        one-time Dogan enrollment code; counts as consent
package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"strings"
	"syscall"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/lasse-tech/palaver/server/internal/api"
	"github.com/lasse-tech/palaver/server/internal/db"
	"github.com/lasse-tech/palaver/server/internal/dogan"
	"github.com/lasse-tech/palaver/server/internal/logbuf"
	"github.com/lasse-tech/palaver/server/internal/store"
	"github.com/lasse-tech/palaver/server/internal/voice"
)

// version is set at build time via -ldflags "-X main.version=...".
var version = "dev"

const usage = `usage: palaverd [-env FILE] <serve|migrate|invite|grant|owner|profile|doctor|version> [flags]`

func main() {
	os.Exit(run())
}

// run executes the subcommand and returns the process exit code.
func run() int {
	global := flag.NewFlagSet("palaverd", flag.ContinueOnError)
	global.Usage = func() { fmt.Fprintln(os.Stderr, usage) }
	envFile := global.String("env", "", "load this environment file first")
	if err := global.Parse(os.Args[1:]); err != nil || global.NArg() < 1 {
		if err == nil {
			global.Usage()
		}
		return 2
	}
	if *envFile != "" {
		if err := loadEnvFile(*envFile); err != nil {
			slog.Error("palaverd failed", "err", err)
			return 1
		}
	}
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	var err error
	switch cmd, args := global.Arg(0), global.Args()[1:]; cmd {
	case "serve":
		err = serve(ctx)
	case "migrate":
		err = migrate(ctx)
	case "invite":
		err = invite(ctx, args)
	case "grant":
		err = grant(ctx, args)
	case "owner":
		err = owner(ctx, args)
	case "profile":
		err = profile(ctx, args)
	case "doctor":
		err = doctor(ctx)
	case "version":
		fmt.Println(version)
	default:
		fmt.Fprintln(os.Stderr, usage)
		return 2
	}
	if err != nil {
		slog.Error("palaverd failed", "err", err)
		return 1
	}
	return 0
}

func openDB(ctx context.Context) (*pgxpool.Pool, error) {
	dsn := os.Getenv("PALAVER_DATABASE_URL")
	if dsn == "" {
		return nil, errors.New("PALAVER_DATABASE_URL is not set")
	}
	pool, err := db.Open(ctx, dsn)
	if err != nil {
		return nil, err
	}
	if err := db.Migrate(ctx, pool); err != nil {
		pool.Close()
		return nil, err
	}
	return pool, nil
}

func migrate(ctx context.Context) error {
	pool, err := openDB(ctx)
	if err != nil {
		return err
	}
	pool.Close()
	return nil
}

// logEntries is the size of the in-memory log buffer.
const logEntries = 1000

func serve(ctx context.Context) error {
	// stderr plus buffer for GET /api/server/log
	logs := logbuf.New(logEntries)
	slog.SetDefault(slog.New(logbuf.NewHandler(logs, slog.NewTextHandler(os.Stderr, nil))))

	vi, err := voice.NewIssuer(voice.Config{
		URL:        os.Getenv("PALAVER_LIVEKIT_URL"),
		APIURL:     os.Getenv("PALAVER_LIVEKIT_API_URL"),
		APIKey:     os.Getenv("PALAVER_LIVEKIT_API_KEY"),
		APISecret:  os.Getenv("PALAVER_LIVEKIT_API_SECRET"),
		RoomPrefix: os.Getenv("PALAVER_LIVEKIT_ROOM_PREFIX"),
	})
	if err != nil {
		return err
	}
	openReg, err := boolEnv("PALAVER_OPEN_REGISTRATION")
	if err != nil {
		return err
	}
	trusted, err := prefixesEnv("PALAVER_TRUSTED_PROXIES")
	if err != nil {
		return err
	}
	auditDays, err := daysEnv("PALAVER_AUDIT_DAYS", api.DefaultAuditDays)
	if err != nil {
		return err
	}
	pendingDays, err := daysEnv("PALAVER_PENDING_DAYS", 0)
	if err != nil {
		return err
	}
	quota, err := attachmentsEnv()
	if err != nil {
		return err
	}
	privacyURL, err := httpsEnv("PALAVER_PRIVACY_URL")
	if err != nil {
		return err
	}
	imprintURL, err := httpsEnv("PALAVER_IMPRINT_URL")
	if err != nil {
		return err
	}
	doganURL, publicURL, webURL, err := doganEnv()
	if err != nil {
		return err
	}
	pool, err := openDB(ctx)
	if err != nil {
		return err
	}
	defer pool.Close()
	st := store.New(pool)

	listen := os.Getenv("PALAVER_LISTEN")
	if listen == "" {
		listen = "127.0.0.1:8080"
	}
	var reporter *dogan.Client
	if doganURL != "" {
		reporter = dogan.New(dogan.Config{
			URL:        doganURL,
			EnrollCode: strings.TrimSpace(os.Getenv("PALAVER_DOGAN_ENROLL")),
			PublicURL:  publicURL,
			WebURL:     webURL,
			Version:    version,
		}, st)
	}
	handler := api.New(st, vi, api.Options{
		Version: version, OpenRegistration: openReg, TrustedProxies: trusted, Log: logs, AuditDays: auditDays,
		Dogan: reporter, PrivacyURL: privacyURL, ImprintURL: imprintURL, Attachments: quota,
	})
	srv := &http.Server{
		Addr:              listen,
		Handler:           handler,
		ReadHeaderTimeout: 10 * time.Second,
		ReadTimeout:       30 * time.Second,
		WriteTimeout:      30 * time.Second,
		IdleTimeout:       2 * time.Minute,
	}

	go prune(ctx, st, handler, auditDays, pendingDays)
	// presence timeouts, voice occupancy; closes event connections on shutdown
	go handler.Run(ctx)
	if reporter != nil {
		reporter.SetCollect(handler.DoganReport)
		go reporter.Run(ctx)
	}

	errc := make(chan error, 1)
	go func() {
		slog.Info("listening", "addr", listen, "version", version, "open_registration", openReg)
		errc <- srv.ListenAndServe()
	}()

	select {
	case err := <-errc:
		return fmt.Errorf("listen: %w", err)
	case <-ctx.Done():
	}
	shutdownCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), 10*time.Second)
	defer cancel()
	if err := srv.Shutdown(shutdownCtx); err != nil {
		return fmt.Errorf("shutdown: %w", err)
	}
	return nil
}

// prune deletes expired sessions, guests, audit entries older than auditDays
// and accounts pending for more than pendingDays (0: never) hourly.
func prune(ctx context.Context, st *store.Store, srv *api.Server, auditDays, pendingDays int) {
	ticker := time.NewTicker(time.Hour)
	defer ticker.Stop()
	for {
		if n, err := st.DeleteExpiredSessions(ctx); err != nil {
			slog.WarnContext(ctx, "prune sessions", "err", err)
		} else if n > 0 {
			slog.InfoContext(ctx, "pruned sessions", "count", n)
		}
		if n, err := st.DeleteExpiredGuests(ctx); err != nil {
			slog.WarnContext(ctx, "prune guests", "err", err)
		} else if n > 0 {
			slog.InfoContext(ctx, "pruned guests", "count", n)
		}
		if n, err := st.DeleteOldAudit(ctx, auditDays); err != nil {
			slog.WarnContext(ctx, "prune audit log", "err", err)
		} else if n > 0 {
			slog.InfoContext(ctx, "pruned audit log", "count", n)
		}
		if pendingDays > 0 {
			if n, err := srv.DropOldPending(ctx, pendingDays); err != nil {
				slog.WarnContext(ctx, "prune pending accounts", "err", err)
			} else if n > 0 {
				slog.InfoContext(ctx, "pruned pending accounts", "count", n)
			}
		}
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
		}
	}
}
