// SPDX-FileCopyrightText: 2026 lasse tech, Lars Gossard
// SPDX-License-Identifier: AGPL-3.0-or-later

package main

import (
	"context"
	"crypto/tls"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"strings"
	"time"

	"github.com/lasse-tech/palaver/server/internal/db"
	"github.com/lasse-tech/palaver/server/internal/store"
	"github.com/lasse-tech/palaver/server/internal/voice"
)

// certWarnDays: report certificates expiring sooner.
const certWarnDays = 14

// doctor checks an installation read-only and prints fixes.
func doctor(ctx context.Context) error {
	d := &checkup{
		client: &http.Client{Timeout: 10 * time.Second},
		site:   installFromEnv(),
	}
	d.config()
	d.database(ctx)
	d.appServer(ctx)
	d.liveKitAPI(ctx)
	d.public(ctx)
	d.liveKitPublic(ctx)
	fmt.Println()
	fmt.Println("Not checked from here: the UDP ports for voice. Open 3478/UDP, 30000-30100/UDP")
	fmt.Println("and 50000-60000/UDP, and 7881/TCP, in the firewall (and forward them on a home")
	fmt.Println("router); a voice channel that connects but stays silent points there.")
	if d.failed > 0 {
		return fmt.Errorf("%d check(s) failed", d.failed)
	}
	return nil
}

// install names command, unit and configuration in hints; defaults as
// INSTALL.md, overridden by PALAVER_CTL, PALAVER_UNIT, PALAVER_ENV_FILE.
type install struct {
	ctl, unit, envFile string
}

func installFromEnv() install {
	or := func(name, def string) string {
		if v := strings.TrimSpace(os.Getenv(name)); v != "" {
			return v
		}
		return def
	}
	envFile := or("PALAVER_ENV_FILE", "/opt/palaver/etc/palaverd.env")
	return install{
		ctl:     or("PALAVER_CTL", "sudo -u palaver /opt/palaver/bin/palaverd -env "+envFile),
		unit:    or("PALAVER_UNIT", "palaverd"),
		envFile: envFile,
	}
}

type checkup struct {
	client *http.Client
	failed int

	// set by config
	listen     string
	publicURL  *url.URL
	liveKitURL *url.URL
	// site: command, unit and configuration for hints.
	site install
	// webURL: web client address if not the root (PALAVER_WEB_URL).
	webURL string
}

func (d *checkup) ok(what, format string, args ...any) {
	fmt.Printf("ok    %-16s %s\n", what, fmt.Sprintf(format, args...))
}

func (d *checkup) warn(what, format string, args ...any) {
	fmt.Printf("warn  %-16s %s\n", what, fmt.Sprintf(format, args...))
}

func (d *checkup) fail(what, format string, args ...any) {
	d.failed++
	fmt.Printf("FAIL  %-16s %s\n", what, fmt.Sprintf(format, args...))
}

// config validates the environment like serve, plus doctor's own settings.
func (d *checkup) config() {
	const what = "configuration"
	bad := false
	for _, name := range []string{"PALAVER_DATABASE_URL", "PALAVER_LIVEKIT_URL", "PALAVER_LIVEKIT_API_KEY", "PALAVER_LIVEKIT_API_SECRET"} {
		if os.Getenv(name) == "" {
			d.fail(what, "%s is not set (%s; run doctor as `%s doctor`)", name, d.site.envFile, d.site.ctl)
			bad = true
		}
	}
	if os.Getenv("PALAVER_LIVEKIT_API_SECRET") == "secret" {
		d.warn(what, "PALAVER_LIVEKIT_API_SECRET is the well-known secret of livekit-server --dev; use the one from livekit.yaml")
	}
	if _, err := boolEnv("PALAVER_OPEN_REGISTRATION"); err != nil {
		d.fail(what, "%v", err)
		bad = true
	}
	if _, err := prefixesEnv("PALAVER_TRUSTED_PROXIES"); err != nil {
		d.fail(what, "%v", err)
		bad = true
	}
	if _, err := daysEnv("PALAVER_AUDIT_DAYS", 1); err != nil {
		d.fail(what, "%v", err)
		bad = true
	}
	if _, err := daysEnv("PALAVER_PENDING_DAYS", 0); err != nil {
		d.fail(what, "%v", err)
		bad = true
	}
	if _, err := attachmentsEnv(); err != nil {
		d.fail(what, "%v", err)
		bad = true
	}
	for _, name := range []string{"PALAVER_PRIVACY_URL", "PALAVER_IMPRINT_URL"} {
		if _, err := httpsEnv(name); err != nil {
			d.fail(what, "%v", err)
			bad = true
		}
	}
	if _, _, _, err := doganEnv(); err != nil {
		d.fail(what, "%v", err)
		bad = true
	}
	if v := os.Getenv("PALAVER_LIVEKIT_URL"); v != "" {
		u, err := url.Parse(v)
		switch {
		case err != nil || u.Host == "" || (u.Scheme != "wss" && u.Scheme != "ws"):
			d.fail(what, "PALAVER_LIVEKIT_URL %q is not a ws(s):// URL", v)
			bad = true
		case u.Scheme == "ws":
			d.warn(what, "PALAVER_LIVEKIT_URL uses ws://: clients on https (web, Android) cannot connect to it")
			d.liveKitURL = u
		default:
			d.liveKitURL = u
		}
	}
	d.listen = os.Getenv("PALAVER_LISTEN")
	if d.listen == "" {
		d.listen = "127.0.0.1:8080"
	}
	if v := os.Getenv("PALAVER_PUBLIC_URL"); v == "" {
		d.warn(what, "PALAVER_PUBLIC_URL is not set: the checks from outside are skipped")
	} else if u, err := url.Parse(v); err == nil && u.Host != "" {
		d.publicURL = u
	}
	d.webURL = strings.TrimSpace(os.Getenv("PALAVER_WEB_URL"))
	if !bad {
		d.ok(what, "complete")
	}
}

func (d *checkup) database(ctx context.Context) {
	const what = "database"
	dsn := os.Getenv("PALAVER_DATABASE_URL")
	if dsn == "" {
		return
	}
	pool, err := db.Open(ctx, dsn)
	if err != nil {
		d.fail(what, "%v (is PostgreSQL running, and does the database palaver belong to the user palaver?)", err)
		return
	}
	defer pool.Close()
	pending, err := db.Pending(ctx, pool)
	if err != nil {
		d.fail(what, "%v", err)
		return
	}
	if len(pending) > 0 {
		d.warn(what, "reachable, %d migration(s) not applied yet: palaverd has not started on this version (systemctl status %s)", len(pending), d.site.unit)
		return
	}
	st := store.New(pool)
	d.attachments(ctx, st)
	n, err := st.CountUsers(ctx)
	if err != nil {
		d.fail(what, "%v", err)
		return
	}
	if n == 0 {
		d.warn(what, "reachable, no accounts yet: create the first admin with `%s invite -role Admin`", d.site.ctl)
		return
	}
	d.ok(what, "reachable, %d account(s)", n)
}

// attachments compares the stored files with PALAVER_ATTACHMENTS_SERVER_MB.
func (d *checkup) attachments(ctx context.Context, st *store.Store) {
	const what = "attachments"
	quota, err := attachmentsEnv()
	if err != nil {
		return // reported by config
	}
	used, err := st.AttachmentUsage(ctx)
	if err != nil {
		d.fail(what, "%v", err)
		return
	}
	if used >= quota.Server/10*9 {
		d.warn(what, "%d of %d MB used: uploads stop at the limit (PALAVER_ATTACHMENTS_SERVER_MB in %s)",
			used>>20, quota.Server>>20, d.site.envFile)
		return
	}
	d.ok(what, "%d of %d MB used", used>>20, quota.Server>>20)
}

// appServer checks the running palaverd directly, bypassing nginx.
func (d *checkup) appServer(ctx context.Context) {
	const what = "palaverd"
	if _, err := d.get(ctx, "http://"+d.listen+"/api/registration"); err != nil {
		d.fail(what, "not answering on %s: %v (systemctl status %s; journalctl --namespace=palaver -u %s)", d.listen, err, d.site.unit, d.site.unit)
		return
	}
	d.ok(what, "answers on %s", d.listen)
}

func (d *checkup) liveKitAPI(ctx context.Context) {
	const what = "LiveKit API"
	vi, err := voice.NewIssuer(voice.Config{
		URL:        os.Getenv("PALAVER_LIVEKIT_URL"),
		APIURL:     os.Getenv("PALAVER_LIVEKIT_API_URL"),
		APIKey:     os.Getenv("PALAVER_LIVEKIT_API_KEY"),
		APISecret:  os.Getenv("PALAVER_LIVEKIT_API_SECRET"),
		RoomPrefix: os.Getenv("PALAVER_LIVEKIT_ROOM_PREFIX"),
	})
	if err != nil {
		return
	}
	if err := vi.Ping(ctx); err != nil {
		d.fail(what, "%v (systemctl status livekit; key and secret must match /opt/palaver/etc/livekit.yaml)", err)
		return
	}
	d.ok(what, "answers, key and secret accepted")
}

// public checks DNS, TLS, nginx, API and the web client with its CSP.
func (d *checkup) public(ctx context.Context) {
	if d.publicURL == nil {
		return
	}
	const what = "public address"
	base := strings.TrimSuffix(d.publicURL.String(), "/")
	resp, err := d.get(ctx, base+"/api/registration")
	if err != nil {
		d.fail(what, "%s/api/ not reachable from this server: %v%s", base, err, loopbackHint)
		return
	}
	d.ok(what, "%s/api/ answers", base)
	d.certificate(resp)

	const web = "web client"
	// Landing page at the root: web client at webURL.
	pageURL := base + "/"
	if d.webURL != "" {
		pageURL = d.webURL
	}
	page, err := d.get(ctx, pageURL)
	if err != nil {
		d.fail(web, "%s does not serve it: %v", pageURL, err)
		return
	}
	csp := page.header.Get("Content-Security-Policy")
	switch {
	case csp == "":
		d.fail(web, "served without a Content-Security-Policy header (nginx site not the one from INSTALL.md?)")
	case d.liveKitURL != nil && !strings.Contains(csp, "wss://"+d.liveKitURL.Host):
		d.fail(web, "its CSP does not allow wss://%s: voice fails in the browser", d.liveKitURL.Host)
	default:
		d.ok(web, "served, CSP allows LiveKit")
	}
}

func (d *checkup) certificate(resp fetched) {
	const what = "certificate"
	if resp.tls == nil || len(resp.tls.PeerCertificates) == 0 {
		d.warn(what, "none: the public address is plain http, clients need https")
		return
	}
	left := time.Until(resp.tls.PeerCertificates[0].NotAfter)
	days := int(left.Hours() / 24)
	if days < certWarnDays {
		d.warn(what, "expires in %d day(s): is certbot renewing it? (systemctl list-timers certbot*)", days)
		return
	}
	d.ok(what, "valid for %d more days", days)
}

// liveKitPublic checks LiveKit signalling through nginx ("OK" on its root).
func (d *checkup) liveKitPublic(ctx context.Context) {
	if d.liveKitURL == nil || d.publicURL == nil {
		return
	}
	const what = "LiveKit public"
	u := *d.liveKitURL
	u.Scheme = strings.Replace(u.Scheme, "ws", "http", 1)
	u.Path = strings.TrimSuffix(u.Path, "/") + "/"
	res, err := d.get(ctx, u.String())
	if err != nil {
		d.fail(what, "%s not reachable: %v%s", u.String(), err, loopbackHint)
		return
	}
	// 200 alone may be the web client.
	if strings.TrimSpace(res.body) != "OK" {
		d.fail(what, "%s is not LiveKit (the nginx site needs the /livekit/ location from INSTALL.md)", u.String())
		return
	}
	d.ok(what, "%s answers", u.String())
}

// loopbackHint follows a failed check against the public address.
const loopbackHint = " (behind a home router without NAT loopback this fails even when it works" +
	" from outside: then open the address from another device)"

// fetched is the part of a response the checks use.
type fetched struct {
	header http.Header
	tls    *tls.ConnectionState
	body   string
}

// get fetches u, failing on anything but 200; reads at most 4 KiB.
func (d *checkup) get(ctx context.Context, u string) (fetched, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, u, nil)
	if err != nil {
		return fetched{}, err
	}
	r, err := d.client.Do(req)
	if err != nil {
		var cert *tls.CertificateVerificationError
		if errors.As(err, &cert) {
			return fetched{}, fmt.Errorf("certificate not accepted: %w", err)
		}
		return fetched{}, err
	}
	defer func() { _ = r.Body.Close() }()
	body, err := io.ReadAll(io.LimitReader(r.Body, 4096))
	if err != nil {
		return fetched{}, err
	}
	if r.StatusCode != http.StatusOK {
		return fetched{}, fmt.Errorf("HTTP %d", r.StatusCode)
	}
	return fetched{header: r.Header, tls: r.TLS, body: string(body)}, nil
}
