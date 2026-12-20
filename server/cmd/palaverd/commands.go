// SPDX-FileCopyrightText: 2026 lasse tech, Lars Gossard
// SPDX-License-Identifier: AGPL-3.0-or-later

package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"log/slog"
	"strings"
	"time"

	"github.com/lasse-tech/palaver/server/internal/api"
	"github.com/lasse-tech/palaver/server/internal/auth"
	"github.com/lasse-tech/palaver/server/internal/store"
)

// invite creates an invite from the command line.
func invite(ctx context.Context, args []string) error {
	fs := flag.NewFlagSet("invite", flag.ContinueOnError)
	role := fs.String("role", "", "role granted to users of this invite (default: the server's default role)")
	uses := fs.Int("uses", 1, "how many accounts may be created with it")
	valid := fs.Duration("valid", 24*time.Hour, "how long the invite stays valid")
	bot := fs.Bool("bot", false, "the accounts made with it are bots, shown with a badge")
	if err := fs.Parse(args); err != nil {
		return fmt.Errorf("parse flags: %w", err)
	}
	if *uses < 1 || *valid <= 0 {
		return errors.New("-uses must be at least 1 and -valid positive")
	}

	pool, err := openDB(ctx)
	if err != nil {
		return err
	}
	defer pool.Close()
	st := store.New(pool)

	var roleID int64
	if *role == "" {
		roleID, err = st.DefaultRoleID(ctx)
	} else {
		roleID, err = st.RoleID(ctx, *role)
	}
	if err != nil {
		return fmt.Errorf("role %q: %w", *role, err)
	}
	code, hash := auth.NewToken()
	expiresAt := time.Now().Add(*valid)
	if err := st.CreateInvite(ctx, hash, roleID, nil, *uses, expiresAt, *bot); err != nil {
		return err
	}
	// no actor: command line
	if err := st.AddAudit(ctx, store.AuditRecord{
		Action: api.AuditInviteCreated, TargetType: store.AuditRole, TargetID: &roleID,
		Details: map[string]any{"max_uses": *uses, "valid_hours": valid.Hours(), "bot": *bot, "source": "cli"},
	}); err != nil {
		slog.ErrorContext(ctx, "write audit log", "action", api.AuditInviteCreated, "err", err)
	}
	name := *role
	if name == "" {
		name = "default"
	}
	fmt.Printf("%s\n(role %s, %d use(s), valid until %s)\n", code, name, *uses, expiresAt.Format(time.RFC3339))
	return nil
}

// grant gives an account one more role, e.g. Admin for an account made with a member invite.
func grant(ctx context.Context, args []string) error {
	if len(args) != 2 || strings.TrimSpace(args[0]) == "" || strings.TrimSpace(args[1]) == "" {
		return errors.New("usage: palaverd grant <username> <role>")
	}
	username, role := strings.TrimSpace(args[0]), strings.TrimSpace(args[1])
	pool, err := openDB(ctx)
	if err != nil {
		return err
	}
	defer pool.Close()
	st := store.New(pool)
	userID, roleID, err := st.GrantRole(ctx, username, role)
	if errors.Is(err, store.ErrNotFound) {
		return fmt.Errorf("no admitted account %q or no role %q", username, role)
	}
	if err != nil {
		return err
	}
	// no actor: command line
	if err := st.AddAudit(ctx, store.AuditRecord{
		Action: api.AuditUserRoles, TargetType: store.AuditUser, TargetID: &userID,
		Details: map[string]any{"granted": role, "role_id": roleID, "source": "cli"},
	}); err != nil {
		slog.ErrorContext(ctx, "write audit log", "action", api.AuditUserRoles, "err", err)
	}
	fmt.Printf("%s: role %s (sign in again or reload to see it)\n", username, role)
	return nil
}

// owner sets the server owner (decides about Dogan).
func owner(ctx context.Context, args []string) error {
	if len(args) != 1 || strings.TrimSpace(args[0]) == "" {
		return errors.New("usage: palaverd owner <username>")
	}
	pool, err := openDB(ctx)
	if err != nil {
		return err
	}
	defer pool.Close()
	id, err := store.New(pool).SetServerOwner(ctx, strings.TrimSpace(args[0]))
	if errors.Is(err, store.ErrNotFound) {
		return fmt.Errorf("no account named %q", args[0])
	}
	if err != nil {
		return err
	}
	fmt.Printf("owner: %s (account %d)\n", args[0], id)
	return nil
}

// profile sets the server's name and/or subtitle, with the rules of PATCH
// /api/server; without flags it prints both. Running clients see the change
// on their next refresh of the server details (no live event from here).
func profile(ctx context.Context, args []string) error {
	fs := flag.NewFlagSet("profile", flag.ContinueOnError)
	nameFlag := fs.String("name", "", "the server's name (1 to 64 characters)")
	subtitleFlag := fs.String("subtitle", "", `the line under the name (up to 64 characters; "" removes it)`)
	if err := fs.Parse(args); err != nil {
		return fmt.Errorf("parse flags: %w", err)
	}
	if fs.NArg() > 0 {
		return errors.New(`usage: palaverd profile [-name NAME] [-subtitle SUBTITLE]`)
	}
	set := map[string]bool{}
	fs.Visit(func(f *flag.Flag) { set[f.Name] = true })
	name, ok := api.ServerName(*nameFlag)
	if set["name"] && !ok {
		return errors.New("-name must have 1 to 64 characters")
	}
	subtitle, ok := api.ServerSubtitle(*subtitleFlag)
	if set["subtitle"] && !ok {
		return errors.New("-subtitle must have at most 64 characters")
	}

	pool, err := openDB(ctx)
	if err != nil {
		return err
	}
	defer pool.Close()
	st := store.New(pool)
	oldName, err := st.ServerName(ctx)
	if err != nil {
		return err
	}
	oldSubtitle, err := st.ServerSubtitle(ctx)
	if err != nil {
		return err
	}
	if !set["name"] {
		name = oldName
	} else if err := st.SetServerName(ctx, name); err != nil {
		return err
	}
	if !set["subtitle"] {
		subtitle = oldSubtitle
	} else if err := st.SetServerSubtitle(ctx, subtitle); err != nil {
		return err
	}
	// no actor: command line
	audit := func(action, key, from, to string) {
		if from == to {
			return
		}
		if err := st.AddAudit(ctx, store.AuditRecord{
			Action: action, TargetType: store.AuditServer, TargetName: name,
			Details: map[string]any{key: map[string]any{"from": from, "to": to}, "source": "cli"},
		}); err != nil {
			slog.ErrorContext(ctx, "write audit log", "action", action, "err", err)
		}
	}
	audit(api.AuditServerRenamed, "name", oldName, name)
	audit(api.AuditServerSubtitle, "subtitle", oldSubtitle, subtitle)
	fmt.Printf("name: %s\nsubtitle: %s\n", name, subtitle)
	return nil
}
