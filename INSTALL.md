# Installing a Palaver server

| Component | Purpose | Path on `chat.example.org` |
|---|---|---|
| palaverd | accounts, channels, text | `/api/` |
| LiveKit | voice, video, screen sharing | `/livekit/` |
| web client | browser app | `/` |
| nginx | TLS (Let's Encrypt), reverse proxy | ports 80, 443 |
| PostgreSQL | data | – |

Without the apt repository, from the release files: [INSTALL-TARBALL.md](INSTALL-TARBALL.md)

Updates: [UPDATE.md](UPDATE.md)

Placeholders in the commands:

| Placeholder | Replace with |
|---|---|
| `chat.example.org` | your domain name |
| `you@example.org` | e-mail address for Let's Encrypt |
| `<livekit-key>`, `<livekit-secret>` | output of [step 6](#6-palaverd), "Generate the LiveKit API …" |
| `<cert-name>` | existing certificate only: its name |
| `2026-10-11` | date of the backup (file names) |
| `vi` | editor of your choice |

## Contents

1. [Requirements](#1-requirements)
2. [Packages](#2-packages)
3. [Palaver repository](#3-palaver-repository)
4. [Palaver package](#4-palaver-package)
5. [PostgreSQL](#5-postgresql)
6. [palaverd](#6-palaverd)
7. [LiveKit](#7-livekit)
8. [nginx and certificate](#8-nginx-and-certificate)
9. [Start](#9-start)
10. [First admin](#10-first-admin)
11. [Check](#11-check)
- [Backup](#backup)
- [Uninstall](#uninstall)
- [Optional: existing certificate](#optional-existing-certificate)
- [Optional: hourly log rotation](#optional-hourly-log-rotation)
- [Optional: fast nginx stop](#optional-fast-nginx-stop)
- [Behind a home router](#behind-a-home-router)
- [Configuration reference](#configuration-reference)
- [Files](#files)
- [Troubleshooting](#troubleshooting)

## 1. Requirements

- OS: Debian 13 or a derivative based on Debian 13 or Ubuntu 24.04+ (e.g. Ubuntu, Linux Mint 22)
- architecture: amd64 (x86_64)
- public IPv4 address
- domain name with an A record to the server's public IPv4 address, e.g. `chat.example.org`
- e-mail address for Let's Encrypt
- shell access with `sudo`
- basic Linux administration skills

| Group | CPU | RAM | Disk |
|---|---|---|---|
| a few friends | 1 core | 2 GB | 20 GB |
| 20–30 people with screen sharing | 2 cores | 4 GB | 40 GB |

- bandwidth: ~1 Mbit/s per person in voice, +3–4 Mbit/s per viewer of a 1080p screen share, +0.2–2 Mbit/s per viewer and camera (by tile size)
- attachments: up to 25 MiB each, stored in the database

Open ports to the server:

| Port | Protocol | For |
|---|---|---|
| 80 | TCP | Let's Encrypt, redirect to https |
| 443 | TCP | app, web client, voice signalling |
| 7881 | TCP | voice when UDP is blocked on the user's side |
| 3478 | UDP | STUN/TURN |
| 30000–30100 | UDP | TURN relay |
| 50000–60000 | UDP | voice, video and screen sharing |

Show the system; expected: Debian 13, Ubuntu 24.04 or newer, or a derivative of one of them.

```sh
grep -E '^(PRETTY_NAME|ID|ID_LIKE|VERSION_CODENAME|UBUNTU_CODENAME)=' /etc/os-release
```

Show the architecture; expected: `amd64`.

```sh
dpkg --print-architecture
```

## 2. Packages

| Package | Requirement |
|---|---|
| PostgreSQL | 16 or newer, any source |
| nginx | any source |
| certbot | any source (apt, snap) |
| curl, ca-certificates, openssl | any source |

Install missing:

```sh
sudo apt update
sudo apt install postgresql nginx certbot curl ca-certificates openssl
```

## 3. Palaver repository

Download the repository's key.

```sh
sudo install -d -m 755 /etc/apt/keyrings
sudo curl -fsSLo /etc/apt/keyrings/palaver.gpg https://palaver.social/apt/palaver.gpg
```

Open `/etc/apt/sources.list.d/palaver.list` in an editor.

```sh
sudo vi /etc/apt/sources.list.d/palaver.list
```

Content:

```text
deb [arch=amd64 signed-by=/etc/apt/keyrings/palaver.gpg] https://palaver.social/apt stable main
```

Load the package lists.

```sh
sudo apt update
```

## 4. Palaver package

Install `palaver-server`.

```sh
sudo apt install palaver-server
```

Show the installed version.

```sh
/opt/palaver/bin/palaverd version
```

## 5. PostgreSQL

Start PostgreSQL.

```sh
sudo systemctl enable --now postgresql
```

Create the database role and the database `palaver`.

```sh
sudo -u postgres createuser palaver
sudo -u postgres createdb -O palaver palaver
```

## 6. palaverd

Generate the LiveKit API key (`<livekit-key>`).

```sh
openssl rand -hex 8 | sed 's/^/API/'
```

Generate the LiveKit API secret (`<livekit-secret>`).

```sh
openssl rand -base64 36 | tr -d '/+='
```

Open `/opt/palaver/etc/palaverd.env` in an editor.

```sh
sudo vi /opt/palaver/etc/palaverd.env
```

Content ([reference](#configuration-reference)):

```ini
PALAVER_DATABASE_URL=postgres:///palaver?host=/var/run/postgresql
PALAVER_LISTEN=127.0.0.1:8090
PALAVER_PUBLIC_URL=https://chat.example.org
PALAVER_LIVEKIT_URL=wss://chat.example.org/livekit
PALAVER_LIVEKIT_API_URL=http://127.0.0.1:7880
PALAVER_LIVEKIT_API_KEY=<livekit-key>
PALAVER_LIVEKIT_API_SECRET=<livekit-secret>
PALAVER_OPEN_REGISTRATION=false
```

Make it readable by `palaver` only.

```sh
sudo chown palaver:palaver /opt/palaver/etc/palaverd.env
sudo chmod 600 /opt/palaver/etc/palaverd.env
```

## 7. LiveKit

Download LiveKit 1.13.7 from GitHub and verify it; the line must end in `OK`.

```sh
curl -fLO https://github.com/livekit/livekit/releases/download/v1.13.7/livekit_1.13.7_linux_amd64.tar.gz
echo "6634aeeb2fb1366b6723708ae4320b9d5408106a4c63457c5e845ae3979c90e2  livekit_1.13.7_linux_amd64.tar.gz" | sha256sum -c
```

Unpack and install the binary.

```sh
tar -xzf livekit_1.13.7_linux_amd64.tar.gz livekit-server
sudo install -m 755 livekit-server /opt/palaver/bin/livekit-server
```

Open `/opt/palaver/etc/livekit.yaml` in an editor.

```sh
sudo vi /opt/palaver/etc/livekit.yaml
```

Content:

```yaml
port: 7880
bind_addresses: ["127.0.0.1"]
rtc:
  tcp_port: 7881
  port_range_start: 50000
  port_range_end: 60000
  use_external_ip: false
  # node_ip: 203.0.113.10   # behind NAT only: the public IPv4
turn:
  enabled: true
  domain: chat.example.org
  udp_port: 3478
  relay_range_start: 30000
  relay_range_end: 30100
room:
  empty_timeout: 300
keys:
  <livekit-key>: <livekit-secret>
logging:
  level: info
```

Make it readable by `palaver` only.

```sh
sudo chown palaver:palaver /opt/palaver/etc/livekit.yaml
sudo chmod 600 /opt/palaver/etc/livekit.yaml
```

Open `/etc/systemd/system/livekit.service` in an editor.

```sh
sudo vi /etc/systemd/system/livekit.service
```

Content:

```ini
[Unit]
Description=LiveKit media server for Palaver
After=network-online.target
Wants=network-online.target

[Service]
User=palaver
Group=palaver
ExecStart=/opt/palaver/bin/livekit-server --config /opt/palaver/etc/livekit.yaml
Restart=on-failure
RestartSec=2
LogNamespace=palaver
LimitNOFILE=65536

NoNewPrivileges=yes
ProtectSystem=strict
ProtectHome=yes
PrivateTmp=yes
PrivateDevices=yes

[Install]
WantedBy=multi-user.target
```

## 8. nginx and certificate

Start nginx.

```sh
sudo systemctl enable --now nginx
```

Open `/etc/nginx/sites-available/palaver` in an editor.

```sh
sudo vi /etc/nginx/sites-available/palaver
```

Content:

```nginx
server {
    listen 80;
    listen [::]:80;
    server_name chat.example.org;
    location /.well-known/acme-challenge/ { root /var/www/html; }
    location / { return 404; }
}
```

Enable the site, check and load it.

```sh
sudo ln -sf /etc/nginx/sites-available/palaver /etc/nginx/sites-enabled/palaver
sudo nginx -t && sudo systemctl reload nginx
```

Get the certificate.

```sh
sudo certbot certonly --webroot -w /var/www/html -d chat.example.org -m you@example.org \
    --agree-tos --no-eff-email --non-interactive \
    --deploy-hook "systemctl reload nginx"
```

Open `/etc/nginx/sites-available/palaver` in an editor.

```sh
sudo vi /etc/nginx/sites-available/palaver
```

Content:

```nginx
server {
    listen 80;
    listen [::]:80;
    server_name chat.example.org;

    access_log /var/log/nginx/palaver/access.log;
    error_log /var/log/nginx/palaver/error.log;

    location /.well-known/acme-challenge/ {
        root /var/www/html;
    }
    location / {
        return 301 https://$host$request_uri;
    }
}

server {
    listen 443 ssl;
    listen [::]:443 ssl;
    server_name chat.example.org;

    ssl_certificate /etc/letsencrypt/live/chat.example.org/fullchain.pem;
    ssl_certificate_key /etc/letsencrypt/live/chat.example.org/privkey.pem;
    ssl_protocols TLSv1.2 TLSv1.3;

    access_log /var/log/nginx/palaver/access.log;
    error_log /var/log/nginx/palaver/error.log;

    # largest default body: a minutes update, 1 MiB
    client_max_body_size 2m;

    # server push, one WebSocket per client
    location = /api/events {
        proxy_pass http://127.0.0.1:8090;
        proxy_http_version 1.1;
        proxy_set_header Upgrade $http_upgrade;
        proxy_set_header Connection "upgrade";
        proxy_set_header Host $host;
        proxy_set_header X-Forwarded-For $proxy_add_x_forwarded_for;
        proxy_set_header X-Forwarded-Proto $scheme;
        proxy_read_timeout 1h;
        proxy_send_timeout 1h;
    }

    # profile pictures, server icon: 5 MiB
    location ~ ^/api/(me/avatar|server/icon)$ {
        client_max_body_size 5m;
        proxy_pass http://127.0.0.1:8090;
        proxy_set_header Host $host;
        proxy_set_header X-Forwarded-For $proxy_add_x_forwarded_for;
        proxy_set_header X-Forwarded-Proto $scheme;
    }

    # attachments: 25 MiB
    location ~ ^/api/channels/[0-9]+/attachments$ {
        client_max_body_size 25m;
        proxy_pass http://127.0.0.1:8090;
        proxy_set_header Host $host;
        proxy_set_header X-Forwarded-For $proxy_add_x_forwarded_for;
        proxy_set_header X-Forwarded-Proto $scheme;
    }

    location /api/ {
        proxy_pass http://127.0.0.1:8090;
        proxy_set_header Host $host;
        proxy_set_header X-Forwarded-For $proxy_add_x_forwarded_for;
        proxy_set_header X-Forwarded-Proto $scheme;
    }

    # LiveKit signalling; the trailing slash strips /livekit
    location /livekit/ {
        proxy_pass http://127.0.0.1:7880/;
        proxy_http_version 1.1;
        proxy_set_header Upgrade $http_upgrade;
        proxy_set_header Connection "upgrade";
        proxy_set_header Host $host;
        proxy_read_timeout 1h;
        proxy_send_timeout 1h;
    }

    include snippets/palaver-web.conf;
}
```

Check and load it.

```sh
sudo nginx -t && sudo systemctl reload nginx
```

## 9. Start

Load the units, start LiveKit and palaverd.

```sh
sudo systemctl daemon-reload
sudo systemctl enable --now livekit palaverd
```

Check that palaverd answers; expected: JSON.

```sh
curl -fsS http://127.0.0.1:8090/api/registration
```

## 10. First admin

Create an invite code for the first admin; single use, valid 7 days.

```sh
sudo -u palaver /opt/palaver/bin/palaverd -env /opt/palaver/etc/palaverd.env invite -role Admin -valid 168h
```

- register: Palaver app or `https://chat.example.org` in a browser → server `https://chat.example.org` → **Register** → code
- first admin = server **owner**
- account registered without admin (code without `-role Admin`): give it the role

```sh
sudo -u palaver /opt/palaver/bin/palaverd -env /opt/palaver/etc/palaverd.env grant <username> Admin
```

Optional: make another account the owner.

```sh
sudo -u palaver /opt/palaver/bin/palaverd -env /opt/palaver/etc/palaverd.env owner <username>
```

Optional: set the server's name and subtitle (1–64 and 0–64 characters).

```sh
sudo -u palaver /opt/palaver/bin/palaverd -env /opt/palaver/etc/palaverd.env profile -name "Night Owls" -subtitle "Raid team"
```

- after the first sign-in: consent prompt for anonymous figures to Dogan (monitoring of Palaver servers);
  later under Settings › Server › Contribute
- invite others: **Administration mode** on (Settings › General › Administration, per device) → **Invite people**
  in the channel list

## 11. Check

Run doctor; expected: `ok` on every line.

```sh
sudo -u palaver /opt/palaver/bin/palaverd -env /opt/palaver/etc/palaverd.env doctor
```

- not checked: UDP ports; voice connects but stays silent: [ports](#1-requirements)

## Backup

- database: all data; messages end-to-end encrypted
- `/opt/palaver/etc`: configuration, LiveKit key

Dump the database.

```sh
sudo -u palaver pg_dump -Fc palaver > palaver-2026-10-11.dump
```

Save the configuration.

```sh
sudo tar -czf palaver-etc-2026-10-11.tar.gz -C /opt/palaver etc
```

### Restore

Prerequisite: new server, same domain, steps 1–9.

Restore the configuration.

```sh
sudo tar -xzf palaver-etc-2026-10-11.tar.gz -C /opt/palaver
sudo chown -R palaver:palaver /opt/palaver/etc
```

Stop palaverd.

```sh
sudo systemctl stop palaverd
```

**Destructive:** delete the database of the new server (all its accounts and messages).

```sh
sudo -u postgres dropdb palaver
```

Create it again and load the dump.

```sh
sudo -u postgres createdb -O palaver palaver
sudo -u palaver pg_restore -d palaver palaver-2026-10-11.dump
```

Start everything.

```sh
sudo systemctl restart livekit palaverd
```

## Uninstall

Stop and disable the services.

```sh
sudo systemctl disable --now palaverd livekit
```

Remove the LiveKit unit.

```sh
sudo rm /etc/systemd/system/livekit.service
sudo systemctl daemon-reload
```

Remove the nginx site and reload nginx.

```sh
sudo rm /etc/nginx/sites-enabled/palaver /etc/nginx/sites-available/palaver
sudo nginx -t && sudo systemctl reload nginx
```

Remove LiveKit.

```sh
sudo rm /opt/palaver/bin/livekit-server
```

Remove the package with its snippet, journal and log rotation settings.

```sh
sudo apt purge palaver-server
```

Remove the repository.

```sh
sudo rm /etc/apt/sources.list.d/palaver.list /etc/apt/keyrings/palaver.gpg
sudo apt update
```

**Destructive:** delete the database and its role (all accounts, messages, attachments).

```sh
sudo -u postgres dropdb palaver
sudo -u postgres dropuser palaver
```

**Destructive:** delete the configuration (LiveKit key and secret) and the user `palaver`.

```sh
sudo rm -r /opt/palaver/etc
sudo rmdir /opt/palaver
sudo userdel palaver
```

**Destructive:** delete the certificate.

```sh
sudo certbot delete --cert-name chat.example.org
```

**Destructive:** delete the site's nginx logs (`/var/log/nginx/palaver`).

```sh
sudo rm -r /var/log/nginx/palaver
```

Firewall: this guide creates no rules, so there is nothing to remove here. Close the ports from the table above in your firewall or at your hoster if you opened them for Palaver (keep 80 and 443 if other sites use them).

Kept: packages `postgresql`, `nginx`, `certbot`.

## Optional: existing certificate

For: certificate already in `/etc/letsencrypt/live/<name>/` (e.g. wildcard via DNS challenge) instead of step 8's.

List the certificate names.

```sh
sudo certbot certificates
```

[Step 8](#8-nginx-and-certificate): skip the port-80 site and `certbot certonly`.

After step 8's full site: open `/etc/nginx/sites-available/palaver` in an editor.

```sh
sudo vi /etc/nginx/sites-available/palaver
```

Change:

- `ssl_certificate`, `ssl_certificate_key`: `/etc/letsencrypt/live/chat.example.org/` → `/etc/letsencrypt/live/<cert-name>/`

## Optional: hourly log rotation

For: log floods; nginx logs rotate at 100 MB, but logrotate runs only daily.

Open the drop-in for `logrotate.timer` in an editor.

```sh
sudo install -d /etc/systemd/system/logrotate.timer.d
sudo vi /etc/systemd/system/logrotate.timer.d/hourly.conf
```

Content:

```ini
[Timer]
OnCalendar=
OnCalendar=hourly
```

Reload systemd.

```sh
sudo systemctl daemon-reload
```

## Optional: fast nginx stop

For: `nginx.service: Stopping timed out` on restart or upgrade; open WebSockets keep nginx from stopping within the unit's 5 seconds.

Open nginx's main configuration in an editor.

```sh
sudo vi /etc/nginx/nginx.conf
```

Add at the top level, below `worker_processes`:

```nginx
worker_shutdown_timeout 3s;
```

Check the configuration and reload nginx.

```sh
sudo nginx -t && sudo systemctl reload nginx
```

## Behind a home router

- router: public IPv4 address, static or via dynamic DNS; no DS-Lite or other carrier-grade NAT
- forward all [ports](#1-requirements) to the server
- `/opt/palaver/etc/livekit.yaml`: replace the `# node_ip:` line with `  node_ip: <public IPv4>`; again on
  every address change

Restart LiveKit.

```sh
sudo systemctl restart livekit
```

- doctor's public-address checks may fail without NAT loopback; test from another device

## Configuration reference

- file: `/opt/palaver/etc/palaverd.env` (KEY=VALUE, systemd EnvironmentFile)
- after a change: `sudo systemctl restart palaverd`

| Variable | Default | Meaning |
|---|---|---|
| `PALAVER_DATABASE_URL` | – (required) | PostgreSQL connection string |
| `PALAVER_LISTEN` | `127.0.0.1:8080` | listen address; this guide uses `127.0.0.1:8090` |
| `PALAVER_PUBLIC_URL` | address the owner's client used | public address (`https://chat.example.org`); doctor checks it |
| `PALAVER_LIVEKIT_URL` | – | LiveKit URL for clients (`wss://chat.example.org/livekit`) |
| `PALAVER_LIVEKIT_API_URL` | `PALAVER_LIVEKIT_URL` as http(s) | LiveKit API for palaverd |
| `PALAVER_LIVEKIT_API_KEY` | – | key from `livekit.yaml` |
| `PALAVER_LIVEKIT_API_SECRET` | – | secret from `livekit.yaml` |
| `PALAVER_LIVEKIT_ROOM_PREFIX` | empty | room name prefix (`a-z`, `0-9`, `-`) |
| `PALAVER_OPEN_REGISTRATION` | `false` | `true`: sign-up without invite; an admin lets each account in, until then it sees the landing channel only |
| `PALAVER_PRIVACY_URL` | – | https address of the server's privacy policy; every sign-up has to accept it (guests by invite link are not asked); also linked at sign-in |
| `PALAVER_IMPRINT_URL` | – | https address of the server's legal notice, linked at sign-in; unset: the one of palaver.social |
| `PALAVER_TRUSTED_PROXIES` | localhost | addresses or CIDR prefixes of reverse proxies for `X-Forwarded-For`, comma-separated |
| `PALAVER_AUDIT_DAYS` | `14` | retention of the audit log (with IP addresses) in days |
| `PALAVER_PENDING_DAYS` | – | accounts no admin let in are deleted this many days after sign-up; unset: never |
| `PALAVER_WEB_URL` | – | web client address if not `/` (same host as `PALAVER_PUBLIC_URL`) |
| `PALAVER_DOGAN_URL` | `https://www.lasse-tech.de/dogan` | Dogan reporting; `off`: never report, the owner is not asked |
| `PALAVER_DOGAN_ENROLL` | – | one-time Dogan enrollment code; counts as the owner's consent |
| `PALAVER_CTL`, `PALAVER_UNIT`, `PALAVER_ENV_FILE` | this guide's command, `palaverd`, `/opt/palaver/etc/palaverd.env` | what doctor names in its hints |

- `palaverd -env FILE <command>`: loads the file; variables already in the environment take precedence
- `/opt/palaver/etc/livekit.yaml`: LiveKit settings (LiveKit documentation, `config-sample.yaml` in its repository);
  after a change: `sudo systemctl restart livekit`

## Files

| Path | Content |
|---|---|
| `/opt/palaver/bin/palaverd` | app server (package) |
| `/opt/palaver/bin/livekit-server` | LiveKit |
| `/opt/palaver/web/` | web client (package) |
| `/opt/palaver/etc/` | `palaverd.env`, `livekit.yaml` (user `palaver` only) |
| `/usr/lib/systemd/system/palaverd.service` | service (package) |
| `/etc/systemd/system/livekit.service` | LiveKit service |
| `/etc/systemd/journald@palaver.conf` | journal retention (package) |
| `/etc/nginx/sites-available/palaver` | nginx site |
| `/etc/nginx/snippets/palaver-web.conf` | web client, CSP (package) |
| `/etc/logrotate.d/palaver`, `/var/log/nginx/palaver/` | nginx logs (package) |
| `/etc/apt/sources.list.d/palaver.list`, `/etc/apt/keyrings/palaver.gpg` | Palaver repository |

## Troubleshooting

Doctor: which part fails.

```sh
sudo -u palaver /opt/palaver/bin/palaverd -env /opt/palaver/etc/palaverd.env doctor
```

What palaverd and LiveKit say.

```sh
sudo journalctl --namespace=palaver -u palaverd -u livekit -n 100
```

What nginx says.

```sh
sudo tail -n 50 /var/log/nginx/palaver/error.log
```

| Symptom | Cause |
|---|---|
| certbot fails | port 80/TCP not reachable (hoster's firewall, router), or an AAAA record pointing elsewhere |
| voice connects, no sound | UDP ports ([requirements](#1-requirements)) |
| `nginx.service: Stopping timed out` on restart | open WebSockets ([fast nginx stop](#optional-fast-nginx-stop)) |
| `could not change directory to "/home/…"` from `sudo -u postgres`/`sudo -u palaver` | harmless (no access to your home directory) |
| `palaverd failed err="… PALAVER_DATABASE_URL is not set"` | `-env /opt/palaver/etc/palaverd.env` missing |
| web client without voice in the browser | `PALAVER_LIVEKIT_URL` not on the site's own name (doctor reports it) |

Help requests: attach the output of all three.
