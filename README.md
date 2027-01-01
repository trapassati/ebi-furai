<p align="center">
  <img src="docs/images/icon.png" width="112" height="112" alt="">
</p>

<h1 align="center">Ebi Furai</h1>

<p align="center">
  A self-hosted RSS reader in the spirit of Reeder Classic.<br>
  Made for iPhone and iPad first, at home on the desktop too.
</p>

<p align="center">
  <a href="https://github.com/trapassati/ebi-furai/actions/workflows/ci.yml"><img src="https://github.com/trapassati/ebi-furai/actions/workflows/ci.yml/badge.svg" alt="Tests"></a>
  <a href="https://github.com/trapassati/ebi-furai/releases/latest"><img src="https://img.shields.io/github/v/release/trapassati/ebi-furai?sort=semver" alt="Latest release"></a>
  <a href="LICENSE"><img src="https://img.shields.io/badge/license-AGPL--3.0-7b5cff" alt="AGPL-3.0"></a>
</p>

<p align="center">
  <a href="https://trapassati.github.io/ebi-furai/"><b>Website</b></a> ·
  <a href="#install">Install</a> ·
  <a href="#configuration">Configuration</a> ·
  <a href="CHANGELOG.md">Changelog</a>
</p>

<p align="center">
  <img src="docs/images/iphone-light.webp" width="250" alt="Article list on iPhone">
  <img src="docs/images/iphone-reader-dark.webp" width="250" alt="Reader on iPhone, dark theme">
</p>

<p align="center">
  <img src="docs/images/desktop-light.webp" width="760" alt="Ebi Furai on a computer: sidebar, list and article">
</p>

Ebi Furai is one small server (a single Go binary with SQLite) and an installable web app. You run it on
your own machine: a home server, a Raspberry Pi 5, a NAS, a VPS. Your feeds, your reading and your accounts
stay there.

The interface is in **English and Italian**, chosen from the device's language.

## Features

- **Reading**: unread, today, starred and all articles; folders; full text of truncated articles with one tap
  (or always, per feed); reading time; pictures full screen with zoom; search across everything you have;
  articles read aloud by the device's voice, one after the other if you like.
- **Back where you left off**: a long article left halfway opens again at the same paragraph, on any of your devices;
  the lists show how much of it was read.
- **Podcasts**: episodes play in the article, with speed, skip and the controls on the lock screen. The place is kept
  for every device, and the next episode can follow by itself.
- **Remind me later**: put an article off until this evening, tomorrow, the weekend or a date of your choice. It
  leaves the lists and comes back unread at the top, with a notification if they are on.
- **YouTube channels as feeds**: paste the address of a channel, a handle (@name), a playlist or a video; new
  videos arrive within seconds, play in the app (from youtube-nocookie.com) and the Shorts
  can be hidden channel by channel.
- **Sites without a feed**: paste the address anyway. The feed is looked for in the page's links and at the usual
  paths; when there is none, Ebi Furai builds one from what the site publishes for search engines (the page's
  structured data and its sitemap) and downloads the full text of each article.
- **Read later**: save any page from the browser (a bookmarklet) or from the iPhone's share button (a Shortcut);
  its text is kept in its own collection, offline too.
- **Made for touch**: swipe to star or mark as read, pull to refresh, pull up at the end to mark all as read,
  mark as read while scrolling, "mark the ones above / below as read", undo for every
  bulk action (the ✓ button counts down 5 seconds and takes it back); soft sound effects if you like them.
- **Works offline**: the latest unread articles and the starred ones are kept on the device; what you do
  offline is sent when the connection comes back.
- **Notifications and badge**: a summary of what's unread at the times you choose, with the count on the
  app icon (iOS 16.4 and later, Android, desktop browsers); an alert when a number of new articles you choose has piled
  up; quiet hours.
- **Tidy feeds**: keyword and phrase filters that hide or mark as read ("football", "deal of the day", "horoscope*"),
  in the full text too; duplicates merged across feeds (a newspaper and Google News), ad filtering with EasyList,
  per-feed short names, folders and feeds in the order you drag them into.
- **Feed health**: feeds that stop working are listed with what the error means and what to do; statistics show
  which feeds you read and which you never open.
- **iPad, iPhone Duo and desktop layouts**: two or three columns, side-by-side pages on foldables. On a
  computer it works like a desktop app: commands at the top of each column, a compact list, menus where you
  click, tooltips with the keyboard shortcuts, columns you can resize, interface scale for large screens.
- **Your favourite app too**: Reeder, NetNewsWire and other apps sync through the Google Reader API, with app
  passwords you can revoke one by one.
- **Several users**, each with their own feeds; two-step verification (TOTP) with recovery codes;
  connected devices you can sign out.
- **Protected sign-in**: whoever tries passwords is stopped after a few attempts, for the day if they insist,
  while the devices you already use keep working. The app tells you about it, and about new devices; the attempts of
  the last 30 days are in Settings, with the address.
- **Safe by default**: argon2id passwords, CSRF tokens, sanitized HTML, a strict
  Content-Security-Policy, SSRF protection for every outgoing request, images proxied through the server.
- **Automatic backups** of the database, daily, downloadable and restorable from the app, with copies on a WebDAV
  server (Nextcloud, a NAS…) if you like, encrypted with a secret phrase. How long articles are
  kept is chosen in the app too, where the size of the database is shown.
- **Easy to keep up to date**: the app tells administrators about a new version and what changed. As a Linux service
  it installs it with a button, or by itself at night, after checking its signature, and goes back if it does not
  start.

## Install

You need a Linux machine that is on most of the time, `amd64` or `arm64`: a Raspberry Pi 5 or anything faster.
Pick one of these; neither needs any compiling.

### With Docker (recommended)

Docker Engine with the Compose plugin, on Linux `amd64` or `arm64` (Raspberry Pi 5, most NAS).

```sh
mkdir ebi-furai && cd ebi-furai
curl -fsSLO https://raw.githubusercontent.com/trapassati/ebi-furai/main/compose.yaml
docker compose up -d
docker compose logs ebi-furai | grep "setup code"
```

Open `http://SERVER-ADDRESS:9099`, type the setup code from the log and create the administrator.

To change settings, put a `.env` file next to `compose.yaml` (start from
[`.env.example`](.env.example)) and run `docker compose up -d` again.

### As a Linux service (no Docker)

On Debian, Ubuntu, Raspberry Pi OS and other systemd distributions, `amd64` or `arm64`:

```sh
curl -fsSL https://raw.githubusercontent.com/trapassati/ebi-furai/main/scripts/install.sh | sudo sh
journalctl -u ebi-furai | grep "setup code"
```

The script downloads the latest release, checks its checksum and installs:

| What | Where |
| --- | --- |
| Program | `/usr/local/bin/ebi-furai` |
| Settings | `/etc/ebi-furai/ebi-furai.env` |
| Data (database, backups) | `/var/lib/ebi-furai` |
| Service | `ebi-furai.service` (`systemctl status ebi-furai`) |

Later versions can be installed [from the app](#updating), or by running the same command again. The binaries are also on the
[releases page](https://github.com/trapassati/ebi-furai/releases), with a systemd unit in each archive.

## Reach it from your phone: HTTPS

On your home network the app works at `http://SERVER-ADDRESS:9099`. To install it on the iPhone's Home Screen,
use it away from home and get notifications, it needs an **https** address. Two common ways:

**Cloudflare Tunnel** (no open ports, free): create a tunnel with a public hostname pointing to
`http://localhost:9099`, then in `.env`:

```sh
BIND_ADDR=127.0.0.1      # only the tunnel reaches the port
TRUST_CF_HEADER=true     # the real client address for the sign-in rate limit
```

Don't put Cloudflare Access in front of it: it breaks the web app manifest and the offline worker.

**A reverse proxy** with your own domain, for example [Caddy](https://caddyserver.com/), which gets the
certificate by itself:

```
rss.example.com {
    reverse_proxy localhost:9099
}
```

Either way the app needs a **stable address**: a web app installed on the Home Screen belongs to its address.

## On iPhone and iPad

1. Open the https address in **Safari** and sign in.
2. Tap Share → **Add to Home Screen**, then open the app from its icon.
3. For notifications: Settings → Notifications → turn on "Notifications on this device".

The app shows these steps itself the first time it's opened in Safari.

## Reeder, NetNewsWire and other apps

Ebi Furai speaks the Google Reader API, the one of FreshRSS, so native apps can show your feeds and keep read and
starred articles in sync with the web app: Reeder, NetNewsWire, ReadKit, FeedMe, Fluent Reader and others.

1. In Ebi Furai: Settings → Apps and integrations → **Reeder and other apps** → New app password. Each app gets its own password, which
   works with two-step verification on and can be revoked without touching the others.
2. In the app, add a **FreshRSS** account (or "Google Reader API") with:
   - server: `https://YOUR-ADDRESS/api/greader.php`
   - username: your Ebi Furai username
   - password: the app password

Apps see the same articles as the web app (not the ones hidden by filters; duplicates only once) and load the
pictures straight from the sites, not through the image proxy.

## Coming from another reader

1. In the old reader, export your feeds as **OPML** (FreshRSS, Miniflux, Feedly, Inoreader, NetNewsWire, Reeder
   and almost every other reader can).
2. In Ebi Furai: Settings → Feeds → **Import OPML**. Folders come along; feeds already there are skipped.

What comes along is the list of feeds and their folders. Read and starred articles, saved pages and filters stay
in the old reader: Ebi Furai starts from what the feeds publish now. You can export your own OPML the same way at
any time, so leaving is as easy as arriving.

### How it compares

Ebi Furai is not the only self-hosted reader, and the others are good. In short:

- **FreshRSS** (PHP) has a large catalogue of extensions and themes, and works with MySQL or PostgreSQL as well as
  SQLite. A good choice if you read mostly on a computer or want to extend it.
- **Miniflux** (Go, PostgreSQL) is deliberately minimal and fast, with many integrations to send articles to other
  services. A good choice if you like a plain, text-first interface.
- **Ebi Furai** is made to be used as an app, mostly on iPhone and iPad: offline reading, push notifications and the
  badge, swipe gestures, a desktop layout that behaves like a Mac app, everything in one binary with SQLite. If you
  prefer a native app, all three speak the Google Reader API, so Reeder or NetNewsWire work with any of them.

## Read later

Pages saved for later end up in the **Read later** collection, with their text extracted and ready to read,
offline too; once read they leave it like any article. Settings → Apps and integrations → **Save for later** has the bookmarklet for the
browser and the steps for the iPhone. The Shortcut does a single request, which any other tool can do too:

```
POST https://YOUR-ADDRESS/api/save
Authorization: Bearer <app password>
Content-Type: application/json

{"url": "https://example.com/an-article"}
```

The address can also be sent as a form field `url` or as plain text. A page that cannot be read is kept as a link.

## Configuration

Every setting is optional. With Docker they go in `.env`; with the service in
`/etc/ebi-furai/ebi-furai.env` (then `sudo systemctl restart ebi-furai`).

| Variable | Default | |
| --- | --- | --- |
| `BIND_ADDR` | `0.0.0.0` | Docker only: `127.0.0.1` publishes the port to this machine only |
| `PORT` | `9099` | Docker only: the port on the host |
| `LISTEN_ADDR` | `:9099` | where the server listens |
| `COOKIE_SECURE` | `auto` | Secure cookies when the app is opened over https; `true` / `false` to force |
| `TRUST_CF_HEADER` | `false` | trust `CF-Connecting-IP` (only behind Cloudflare Tunnel) |
| `ADMIN_USER`, `ADMIN_PASSWORD` | | create the administrator at first start instead of the setup page |
| `APP_NAME` | `Ebi Furai` | name in the app and under the Home Screen icon |
| `TZ` | system zone | time zone for "Today" and notification times, e.g. `Europe/Rome` |
| `REFRESH_INTERVAL` | `20m` | how often feeds are refreshed (at least `5m`); each user can choose their own |
| `FETCH_WORKERS` | `4` | feeds downloaded at once |
| `RETENTION_DAYS` | `90` | older articles are deleted (starred ones stay); only the starting value: once an administrator chooses in Settings → Administration → Data and backups, the app's choice applies |
| `IMAGE_PROXY` | `true` | article images go through the server |
| `AD_FILTER_LISTS` | EasyList + EasyList Italia | `https://` filter lists, comma separated |
| `VAPID_SUBJECT` | the app's address | contact for the push services (`mailto:` or `https://`) |
| `DATA_DIR` | `/data` (Docker) | database folder |
| `BACKUPS` | `true` | daily backups |
| `BACKUP_KEEP_DAILY`, `BACKUP_KEEP_WEEKLY` | `7`, `4` | how many are kept |
| `BACKUP_DIR` | `DATA_DIR/backups` | where they go |
| `UPDATE_CHECK` | `true` | look for a new release on GitHub twice a day, and while an administrator uses the app (at most every 5 minutes), and tell the administrators |
| `SOURCE_URL` | this repository | where the source code is offered (see [License](#license)) |
| `PUBLIC_URL` | learned | the address the server is reached at from the internet, for [instant updates](#instant-updates); `off` turns them off |

## Instant updates

Many sites (WordPress.com, Blogger, Medium, Ghost, most podcast hosts and more) announce their feed to a WebSub
hub, which tells the subscribers as soon as something is published. Ebi Furai subscribes every feed that names a
hub, and new articles arrive within seconds instead of at the next refresh. The feed settings show **Instant
updates** where it is on; those feeds are still checked every few hours, in case a notification gets lost.

There is nothing to set up: the server learns its public address the first time an administrator uses the app
from an `https://` address on the internet (a tunnel, a reverse proxy), and follows it if it changes. Opened only
from home (`http://`, a local name or address) the hubs could not reach it, so nothing is subscribed. To give the
address yourself set `PUBLIC_URL` (for example `https://reader.example.com`); `PUBLIC_URL=off` turns instant
updates off.

The hubs call `…/websub/…` on that address, which must be reachable from the internet without signing in (with
Cloudflare Tunnel this works as is; with Cloudflare Access or another login in front, let `/websub/` through). Every
subscription has its own secret, and a notification that is not signed with it is ignored; a notification only
makes the server download the feed as usual. Feeds that need a password are never announced to a hub, and a feed
followed by several people has a single subscription.

To see whether it works, administrators open **Settings › Real time**: the public address and where it comes from,
how many feeds get instant updates, waiting or with errors, the hubs in use, the last notification received, and
what each hub answered when it refused or never confirmed a subscription, with a button to ask again now. Feeds of
other users are not named there.

## Backups and restore

The server saves a compressed copy of the database every day, keeping the last 7 days and 4 weeks. Administrators
see them in **Settings → Administration → Data and backups**, where they can make one now and download it. A backup contains every account
and the feed passwords: keep it somewhere safe, and copy it away from the server now and then.

To keep **copies elsewhere**, in the same page choose "Copy to a WebDAV server" and give the address of a
folder (Nextcloud: `https://YOUR-CLOUD/remote.php/dav/files/USER/Backups/ebi-furai/`), a username and a password
(an app password, where the server has them). Every backup is copied there and the same days and weeks are kept.
The copies hold every account: use a server you trust, or **encrypt them**. Backups can also be deleted from the list, one by one.

**Encrypted copies**: once the folder is set, "Encrypt the copies…" protects them with a secret phrase. The app
suggests one; keep it outside the server, for example in a password manager. The copies already in the folder are
replaced with encrypted ones (empty the trash of your cloud, if it has one). An administrator can see the phrase again
in the app, but if both the server and the phrase are lost, nobody can open the copies. They are standard
[age](https://age-encryption.org) files (`.db.gz.age`): "Restore from a file…" asks for the phrase, and without the
app `age -d -o backup.db.gz backup.db.gz.age` opens them. The backups on the server itself are not encrypted.

To **restore**, in Settings → Administration → Data and backups tap the restore button next to a backup, or "Restore from a file…" for one
you downloaded (also from another Ebi Furai installation), and confirm with your password. The file is checked
first; then the current database is saved as a new backup (to go back if needed), the server restarts with the
restored one, and every device signs in again. The whole database is replaced: every account, feed and article.

If the app cannot start at all, restore by hand. With Docker (the volume is `ebi-furai_data` when the folder is
`ebi-furai`):

```sh
docker compose down
docker run --rm -v ebi-furai_data:/data -v "$PWD":/backup alpine \
  sh -c 'gunzip -c /backup/ebi-furai-YYYY-MM-DD-hhmmss.db.gz > /data/reader.db && rm -f /data/reader.db-wal /data/reader.db-shm && chown 65532:65532 /data/reader.db'
docker compose up -d
```

With the service: `sudo systemctl stop ebi-furai`, `gunzip -c BACKUP.db.gz | sudo tee /var/lib/ebi-furai/reader.db >/dev/null`,
`sudo chown ebi-furai: /var/lib/ebi-furai/reader.db`, `sudo systemctl start ebi-furai`.

## Updating

- Docker: `docker compose pull && docker compose up -d`
- Service: **Update now** in the app, or run the install command again.

Installed apps pick up the new version the next time they are opened. When a new release is out, administrators
see it when they open the app, with what changed and the command for their installation; a dot stays on the
Settings button until the server is updated. They also get a notification on the devices where notifications are
on. `UPDATE_CHECK=false` turns this off: then the server never contacts GitHub.

### Updates from the app (Linux service)

Where Ebi Furai runs as a Linux service, administrators can install a new version with a button, or turn on
**Settings → Administration → Updates → Update automatically**: new versions are then installed between 3 and 5 at
night. It is off until you turn it on. If the service was installed before 1.25.0, run the install command once more
to get this.

The new version is downloaded, and its signature and checksum are checked; then the server stops for a few seconds, the
program and the database are set aside, and the new version starts. If it does not answer, the previous program and
database are put back, and that version is not tried again at night. `journalctl -u ebi-furai-update` tells what happened.

The server itself still has no rights over its program: it only leaves an empty file, and a separate systemd unit
(`ebi-furai-update.path`) then runs the installer, which always takes the latest release from this repository.

Releases are signed from 1.27.0 on. The program already installed holds the public key and refuses a new version that is
not signed, was changed after the signature, or is older. The key that signs is kept by GitHub and used by the release
workflow: this stops whoever replaces the published files, not whoever takes over the GitHub account or the repository.
The first installation and the Docker images are not covered: they trust GitHub. To install by hand without the check,
add `ALLOW_UNSIGNED=1` after `sudo` in the install command.

To rule out
updates from the app altogether: `sudo systemctl disable --now ebi-furai-update.path`.

With Docker the app cannot replace its own container: use the command above.

## Locked out?

If someone loses both the phone and the recovery codes of two-step verification, an administrator turns it off
from their user menu. For the administrator account itself:

```sh
docker compose exec ebi-furai /ebi-furai reset-2fa USERNAME      # Docker
sudo -u ebi-furai env DATA_DIR=/var/lib/ebi-furai /usr/local/bin/ebi-furai reset-2fa USERNAME   # service
```

## Keyboard shortcuts

`J`/`K` next/previous · `M` read/unread · `S` star · `F` full text · `V` open the original · `L` listen · `Shift`+`A` mark all
as read · `/` search · `R` refresh · `1`–`4` collections · `B` show/hide the column · `Esc` back · `?` all shortcuts

## Building from source

Go (the latest stable release) and a POSIX shell:

```sh
git clone https://github.com/trapassati/ebi-furai && cd ebi-furai
scripts/fetch-gsap.sh            # GSAP is downloaded, see "License"
go build -o ebi-furai ./cmd/ebi-furai
DATA_DIR=./data ./ebi-furai
```

Or build the image yourself: `docker compose -f compose.yaml -f compose.build.yaml up -d --build`.
See [CONTRIBUTING.md](CONTRIBUTING.md) for the tests and the layout of the code.

## License

Copyright © 2026 Fartingloud.

Ebi Furai is free software under the **GNU Affero General Public License v3.0** ([LICENSE](LICENSE)). You may use,
study, change and share it, also commercially. If you run a modified version for other people, even only as an
online service, you must offer them its source code under the same license: set `SOURCE_URL` to where you
publish it, and the app links to it from Settings → About.

The animations use [GSAP](https://gsap.com/), which is free to use but not open source (Webflow's Standard
"No Charge" License). It is not kept in this repository: the build downloads it from npm. [NOTICE](NOTICE)
grants the additional permission, under section 7 of the AGPL, to distribute Ebi Furai together with GSAP.

Other components: Lenis, uqr, Heroicons and Tailwind CSS (MIT); the Outfit and M PLUS Rounded 1c fonts (SIL Open
Font License 1.1); EasyList and EasyList Italia (GPL-3.0 or CC BY-SA 3.0, downloaded by the server, not included);
the Go modules listed in Settings → About, whose license files ship in `/licenses` in the Docker image and in the
release archives. The shrimp and koi illustrations are by Fartingloud and part of this project.
