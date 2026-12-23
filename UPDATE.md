# Updating a Palaver server

Prerequisite: server installed per [INSTALL.md](INSTALL.md)

Without the apt repository, from the release files: [UPDATE-TARBALL.md](UPDATE-TARBALL.md)

Placeholders in the commands:

| Placeholder | Replace with |
|---|---|
| `0.3.0` | previous Palaver version as `apt list -a palaver-server` shows it; a pre-release with `~`, e.g. `0.3.2~rc.1` ([way back](#back-to-the-previous-version)) |
| `2026-10-11` | today's date (backup file names) |
| `chat.example.org` | your domain name (INSTALL.md blocks) |
| `<cert-name>` | certificate name, if it differs from the domain |
| `vi` | editor of your choice |

## Contents

1. [Release notes](#1-release-notes)
2. [Backup](#2-backup)
3. [Update](#3-update)
4. [LiveKit](#4-livekit)
5. [Check](#5-check)
- [Once: LiveKit installed by hand](#once-livekit-installed-by-hand)
- [Once: servers installed by hand](#once-servers-installed-by-hand)
- [Once: servers installed with install.sh](#once-servers-installed-with-installsh)
- [Back to the previous version](#back-to-the-previous-version)

## 1. Release notes

- read: release notes of every version after the installed one
- apply: changes listed there (configuration files, nginx site, LiveKit version)

Show the installed version.

```sh
/opt/palaver/bin/palaverd version
```

## 2. Backup

Dump the database.

```sh
sudo -u palaver pg_dump -Fc palaver > palaver-2026-10-11.dump
```

Save the configuration.

```sh
sudo tar -czf palaver-etc-2026-10-11.tar.gz -C /opt/palaver etc
```

## 3. Update

Load the package lists.

```sh
sudo apt update
```

Install the new version; palaverd restarts. A new LiveKit (`palaver-livekit`) restarts too; calls in progress drop.

```sh
sudo apt upgrade
```

Reload nginx: the package may bring new headers for the web client.

```sh
sudo nginx -t && sudo systemctl reload nginx
```

Show the new version.

```sh
/opt/palaver/bin/palaverd version
```

## 4. LiveKit

LiveKit comes with the package `palaver-livekit` in [step 3](#3-update). Show the installed version.

```sh
/opt/palaver/bin/livekit-server --version
```

Set up before that package: once [Once: LiveKit installed by hand](#once-livekit-installed-by-hand).

## 5. Check

Run doctor; expected: no findings.

```sh
sudo -u palaver /opt/palaver/bin/palaverd -env /opt/palaver/etc/palaverd.env doctor
```

Open the web client and log in.

## Once: LiveKit installed by hand

- for: servers set up before the package `palaver-livekit`
- once, after [step 3](#3-update)
- `/opt/palaver/etc/livekit.yaml` stays as it is

Install the package, if `apt upgrade` has not; it replaces `/opt/palaver/bin/livekit-server` and restarts LiveKit, calls in progress drop.

```sh
sudo apt install palaver-livekit
```

**Destructive:** remove the hand-written unit (`/etc/systemd/system/livekit.service`).

```sh
sudo rm /etc/systemd/system/livekit.service
sudo systemctl daemon-reload
```

Enable the package's unit and restart LiveKit with it.

```sh
sudo systemctl reenable livekit
sudo systemctl restart livekit
```

Show the unit's file and its state; expected: `/usr/lib/systemd/system/livekit.service`, `active`.

```sh
systemctl show livekit -p FragmentPath -p ActiveState
```

## Once: servers installed by hand

- for: servers installed per [INSTALL-TARBALL.md](INSTALL-TARBALL.md) or per INSTALL.md before the package `palaver-server`
- once, instead of [step 3](#3-update)

Check that the package is not installed yet; expected: `is not installed`.

```sh
dpkg -s palaver-server
```

Stop and disable palaverd.

```sh
sudo systemctl disable --now palaverd
```

**Destructive:** remove the hand-written unit (`/etc/systemd/system/palaverd.service`).

```sh
sudo rm /etc/systemd/system/palaverd.service
sudo systemctl daemon-reload
```

**Destructive:** remove the hand-written web snippet, log rotation and journal settings (`/etc/nginx/snippets/palaver-web.conf`, `/etc/logrotate.d/palaver`, `/etc/systemd/journald@palaver.conf`).

```sh
sudo rm /etc/nginx/snippets/palaver-web.conf /etc/logrotate.d/palaver /etc/systemd/journald@palaver.conf
```

**Destructive:** remove palaverd and the web client (`/opt/palaver/bin/palaverd`, `/opt/palaver/web`).

```sh
sudo rm /opt/palaver/bin/palaverd
sudo rm -r /opt/palaver/web
```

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

Install `palaver-server` and `palaver-livekit`.

```sh
sudo apt install palaver-server palaver-livekit
```

Check and load nginx.

```sh
sudo nginx -t && sudo systemctl reload nginx
```

Enable and start palaverd.

```sh
sudo systemctl enable --now palaverd
```

Next: [Once: LiveKit installed by hand](#once-livekit-installed-by-hand).

## Once: servers installed with install.sh

- for: servers set up with `install.sh` (Palaver 0.2.x)
- once, after [Once: servers installed by hand](#once-servers-installed-by-hand)
- leftovers: helper script, install log, nginx site without the web snippet

Show the certificate name.

```sh
sudo ls /etc/letsencrypt/live/
```

Keep the old nginx site outside nginx's directories.

```sh
sudo cp /etc/nginx/sites-available/palaver /root/nginx-palaver-2026-10-11.conf
```

Site `/etc/nginx/sites-available/palaver`: full site as in [INSTALL.md, step 8](INSTALL.md#8-nginx-and-certificate).

Certificate name differs from the domain: open `/etc/nginx/sites-available/palaver` in an editor.

```sh
sudo vi /etc/nginx/sites-available/palaver
```

Change:

- `ssl_certificate`, `ssl_certificate_key`: `/etc/letsencrypt/live/chat.example.org/` → `/etc/letsencrypt/live/<cert-name>/`

Check and load it.

```sh
sudo nginx -t && sudo systemctl reload nginx
```

**Destructive:** remove the helper script (`/usr/local/sbin/palaverctl`).

```sh
sudo rm /usr/local/sbin/palaverctl
```

**Destructive:** remove the install log (`/var/log/palaver-install.log`).

```sh
sudo rm /var/log/palaver-install.log
```

**Destructive:** remove install.sh's certificate name file (`/opt/palaver/etc/cert`), if present.

```sh
sudo rm /opt/palaver/etc/cert
```

## Back to the previous version

- for: new version does not work
- database changes are not undone; if needed: dump from [step 2](#2-backup), as in [INSTALL.md, Restore](INSTALL.md#restore)

Show the versions in the repository; use the version column exactly (a pre-release such as `0.3.2-rc.1` is listed as `0.3.2~rc.1`).

```sh
apt list -a palaver-server
```

Install the previous version; palaverd restarts.

```sh
sudo apt install palaver-server=0.3.0
```

Keep apt from upgrading it.

```sh
sudo apt-mark hold palaver-server
```

Before the next update: release it.

```sh
sudo apt-mark unhold palaver-server
```
