<div align="center">

# ngxsee

**See your nginx sites and certificates at a glance. Nothing changes unless you say so.**

[![CI](https://github.com/ttysee/ngxsee/actions/workflows/ci.yml/badge.svg)](https://github.com/ttysee/ngxsee/actions/workflows/ci.yml)
[![Release](https://img.shields.io/github/v/release/ttysee/ngxsee?sort=semver&color=2DB36A)](https://github.com/ttysee/ngxsee/releases)
[![License: MIT](https://img.shields.io/github/license/ttysee/ngxsee?color=2DB36A)](LICENSE)
[![Go version](https://img.shields.io/github/go-mod/go-version/ttysee/ngxsee?color=2DB36A)](go.mod)
![Platform: Linux](https://img.shields.io/badge/platform-linux-2DB36A)
![Default mode: read-only](https://img.shields.io/badge/default-read--only-2DB36A)
[![Signed releases](https://img.shields.io/badge/releases-signed%20with%20cosign-2DB36A)](#verifying-a-download)

[Quick start](#quick-start) · [Principles](#principles) · [Install](#install) · [Usage](#usage) · [nginx in Docker](#nginx-in-docker) · [Modes](#modes) · [What ngxsee changes](#what-ngxsee-changes) · [Limitations](#limitations)

<img src="docs/demo.gif" alt="ngxsee --manage: a list of sites with the days left on each certificate, the selected site's details, what needs attention, and the events: a certificate renewed, a site enabled and nginx reloaded" width="860">

</div>

A Linux terminal UI that reads your nginx configuration and shows every site, where its traffic goes and when its certificate expires. It only reads, unless you start it with `--manage`: then it can enable and disable sites, run `nginx -t` and reload nginx, each after you confirm it.

## At a glance

| You want to know | ngxsee shows |
| --- | --- |
| Which sites does this server have? | Every `server` block of `http` and `stream`, with names, ports and the file and line |
| Where does the traffic go? | The redirect, the `root`, or the backends (`proxy_pass`, `fastcgi_pass`, `grpc_pass`, `uwsgi_pass`, upstreams spelled out) |
| When do certificates expire? | Days left for each certificate, the soonest first, in green, yellow and red |
| What is wrong? | Expiring, expired or unreadable certificates, a certificate that does not match the name, `ssl` without a certificate, duplicate server names, sites that are not enabled, a log directory that does not exist |
| Is nginx in Docker? | `sudo ngxsee -d`: pick the container, and the files are found from its mounts |
| Where does a site write its logs? | The `access_log` and `error_log` of the site, and whether the file and its directory exist (a log is never opened) |
| What changed while I was looking? | *Events*: sites added or gone, certificates renewed or replaced, files read or no longer read, since ngxsee started |
| Can I enable or disable a site? | Yes, but only if you start it with `-m`. It links or unlinks the file in `sites-enabled`, checks with `nginx -t`, undoes the change if that fails, and reloads nginx only when you say so |
| Can I use it in a script? | `--status` for a table, `--json` for scripts, `--check` for cron: the exit status says if anything is wrong |

## Quick start

```sh
curl -fsSL https://raw.githubusercontent.com/ttysee/ngxsee/main/install.sh | sh   # install
ngxsee                                                                                  # look at /etc/nginx/nginx.conf
sudo ngxsee                                                                             # also read certificates only root can read
sudo ngxsee -d                                                                          # nginx in Docker: pick the container
sudo ngxsee -m                                                                          # enable and disable sites, nginx -t, reload
```

- The default is a read-only overview: ngxsee shows the state and writes nothing.
- Changes are available only with `--manage` (`-m`); `-dm` is the same for nginx in Docker.
- ngxsee never edits a file: it only creates or removes links in `sites-enabled`.
- Docker containers are selected explicitly, never silently chosen.

## Principles

- **It looks; it does not change.** Without `--manage`, there is no key that writes anything. A test presses every key and compares the files.
- **You switch management on, not the program.** `--manage` is given at launch; there is no key that turns it on later. Every change is confirmed, and disabling a site asks you to type its name.
- **It never edits your files.** Enabling a site creates a link in `sites-enabled`, disabling removes it; the file in `sites-available` stays as it is. After each change `nginx -t` checks the configuration, and if it fails, the change is undone. nginx is reloaded only when you say so. [What ngxsee changes](#what-ngxsee-changes) lists every action.
- **It does not use the network.** Without `--manage` it starts no program at all, except `docker ps` and `docker inspect` with `--docker` (or your answer `y` when ngxsee asks whether nginx runs in Docker). A test checks that nothing else can be run. Certificates are checked by reading the certificate file, not by connecting to the site.
- **It never reads private keys.** It opens the file named by `ssl_certificate`, never `ssl_certificate_key`.
- **An overview, not monitoring.** It shows the state now. It keeps no history, has no background service and sends no alerts.
- **Honest limits.** [Limitations](#limitations) says what it does not do. `nginx -t` is still the judge of whether a configuration works.
- **Checkable.** Releases are signed ([how to verify](#verifying-a-download)), and the promises above are covered by tests.

## Install

```sh
curl -fsSL https://raw.githubusercontent.com/ttysee/ngxsee/main/install.sh | sh
```

On Debian and Ubuntu you can use the `.deb` from the [Releases](https://github.com/ttysee/ngxsee/releases) page instead (amd64 and arm64):

```sh
sudo apt install ./ngxsee_<version>_amd64.deb
```

The `.deb` also installs the manual: `man ngxsee`.

Or build from source (Go version specified in `go.mod`):

```sh
git clone https://github.com/ttysee/ngxsee && cd ngxsee
make install
```

## Usage

```sh
ngxsee                          # /etc/nginx/nginx.conf
ngxsee /srv/proxy/nginx         # another configuration: a directory (with nginx.conf in it) or a file
ngxsee --status                 # print one reading and exit
ngxsee -d                       # nginx in Docker, pick the container
ngxsee --json                   # the same as JSON, for scripts
ngxsee --check >/dev/null       # exit status 0 if there are no warnings, 1 if there are
sudo ngxsee --manage            # enable and disable sites, nginx -t, reload nginx
sudo ngxsee -dm                 # the same for nginx in Docker (-d -m)
```

### nginx in Docker

```sh
sudo ngxsee -d                      # pick the container from a list
sudo ngxsee -d --container web      # or name it
```

ngxsee reads files on this machine; it does not go into the container. With `-d` it asks Docker (`docker ps`, `docker inspect`, nothing else) which host paths the container mounts, and reads the configuration and certificates from there, translating the container's paths (`/etc/nginx/conf.d`, `/etc/letsencrypt/...`) to the host's. The container must get `/etc/nginx/nginx.conf` or `/etc/nginx` from this machine; if its configuration is only inside the image, ngxsee says so. You always pick the container yourself, even when only one is running. If there is no nginx configuration on this machine, ngxsee asks whether to look in Docker (the default answer is no). Docker usually needs root, hence `sudo`.

By hand, without `-d`, say where the paths are with `--map CONTAINER_PATH=HOST_PATH` (repeatable; the host paths are the sources in `docker inspect NAME --format '{{range .Mounts}}{{.Source}} -> {{.Destination}}{{"\n"}}{{end}}'`):

```sh
sudo ngxsee \
  --map /etc/letsencrypt=/srv/nginx/certbot/conf \
  --map /etc/nginx/conf.d=/srv/nginx/config/conf.d \
  /srv/nginx/config/nginx.conf
```

The longest matching `--map` wins. Relative paths in the configuration (`include conf.d/*.conf;`) are taken as relative to `/etc/nginx`, as in the official image. `--map` can be added to `-d` for what the mounts do not cover. A mapping only changes where files are read from; it never writes.

Flags go before the path. `ngxsee --help` prints this in short, and `?` inside the dashboard shows the keys and what the panels mean.

Exit status: 0 success, 1 error (for example the file cannot be read), 2 wrong command line. `--status` and `--json` return 0 even when something needs attention; read the output, for example:

```sh
ngxsee --json | jq -r '.attention[] | select(.level == "warning") | .text'
```

### In a script or cron

`--check` is `--status` with an exit status that says whether anything is wrong:

| Exit status | Meaning |
| --- | --- |
| 0 | no warnings (notes, such as a certificate that expires in 20 days, are not warnings) |
| 1 | there are warnings |
| 2 | the configuration could not be read, or the command line is wrong |

```sh
# nightly: mail the report only when there is something to say
ngxsee --check > /tmp/ngxsee.txt || mail -s "nginx on $(hostname)" you@example.com < /tmp/ngxsee.txt
```

It prints the same table as `--status` (`--check --json` prints the JSON), so redirect the output to `/dev/null` when only the exit status matters. ngxsee does not remember anything between runs and sends nothing itself; what to do with the result is up to your script.

### What the screen shows

- **Sites:** every `server` block of `http` and `stream`, with a dot for the health of its certificate (green: 30 days or more, yellow: under 30, red: under 14, expired, unreadable or missing, grey: no TLS) and the days left, or the ports.
- **Details:** server names, listen addresses, redirect or root, backends (`proxy_pass`, `fastcgi_pass`, `grpc_pass`, `uwsgi_pass`, with the servers of an `upstream` spelled out), the file and line, the logs (`access_log` and `error_log`, with a note when the file is not created yet or its directory is missing), and the certificate: subject, issuer, expiry and names.
- **Needs attention:**
  - certificates that expire in under 30 days (a warning under 14), have expired, cannot be read, or do not cover the `server_name`;
  - `ssl` on a server without `ssl_certificate`;
  - two servers with the same name on the same address and port;
  - a log (`access_log`, `error_log`) whose directory does not exist, because nginx does not accept such a configuration;
  - files in `sites-available` that are not enabled;
  - parts of the configuration that could not be read (a missing include, a file that is too large).
- **Certificates:** the certificates in use, the one that expires first on top.
- **Events** (only when there are some): what changed since ngxsee started: sites added or gone, certificates renewed, replaced or unreadable, files that are read now or no longer, and the changes you made with `--manage`. They are kept in memory only.

The files are read again every 5 seconds and the selection stays on the same site. The keys are listed under [Keys](#keys).

## Modes

### Overview (default, read-only)

Everything above. The keys that change things are not registered in this mode, and the title says `read-only`.

### Manager (`--manage`)

The title says `manage`, and four more keys work:

- `e` lists the files in `sites-available` that are not enabled; choose one and confirm with `y`.
- `d` disables the file of the selected site. Every site in that file is listed, and you type the file's name to confirm.
- `t` runs `nginx -t` and shows what it says.
- `R` reloads nginx, after `nginx -t` passes; it asks first.

After `e` or `d`, `nginx -t` runs at once. If it fails, the change is undone and its output is shown. If it passes, ngxsee asks whether to reload nginx now; nothing is reloaded without your `y`.

## What ngxsee changes

Without `--manage`, nothing. With `--manage`, only these actions change anything, each after you confirm it:

| Action | Files | nginx |
|--------|-------|-------|
| Enable site (`e`) | creates the link `sites-enabled/<name>` → `sites-available/<name>` | runs `nginx -t`; on failure the link is removed again |
| Disable site (`d`) | removes the link `sites-enabled/<name>`; the file it points to stays | runs `nginx -t`; on failure the link is put back as it was |
| Check (`t`) | none | runs `nginx -t` |
| Reload (`R`, or `y` after a change) | none | runs `nginx -t`, then `systemctl reload nginx` (when nginx is a systemd service) or `nginx -s reload` |

No file is ever written, edited or deleted: only links in `sites-enabled` are created and removed, so there is nothing to back up. A file in `sites-enabled` that is not a link, and sites written straight into `nginx.conf` or `conf.d/`, cannot be disabled; ngxsee says so instead of moving files.

On this machine `nginx -t -c <main file>` checks the configuration ngxsee shows, and a reload is offered only for `/etc/nginx/nginx.conf`, the one the nginx service uses. For a copy of a configuration somewhere else, reload nginx yourself. In Docker mode `nginx -t` and the reload run with `docker exec <container> nginx …`, and a new link points to the path inside the container (`/etc/nginx/sites-available/<name>`), so that nginx there can follow it. `--manage` with `--map` needs `-d`, because ngxsee must know the container.

## Protection against mistakes

- Disabling a site requires typing the name of its file, and the question lists every site in that file.
- After every change `nginx -t` runs; a configuration it refuses is undone at once.
- nginx is never reloaded without a `y`, and a reload runs `nginx -t` first.
- A question is cancelled if its site disappears while the question is open, and a link that changed since you saw it is not touched.
- Only one ngxsee can change a `sites-enabled` directory at a time.
- A dropped SSH session (`SIGHUP`) does not stop a change half way.
- While a change runs, keys wait; it cannot be interrupted half way.
- As root, `nginx`, `systemctl` and `docker` are looked up only in the system directories, never in your `PATH`.
- Names, paths and output read from files and programs are drawn with control characters replaced by `?`, so a file cannot send commands to your terminal.

## Screen

The summary and the site list are on the left, the selected site's details on the right, with *Needs attention*, *Events* and *Certificates* below them as far as the height allows. Below 80 columns the panels are stacked.

## Keys

| Key | Overview | Manager |
|-----|---------|---------|
| ↑/↓, j/k | Select site | Select site |
| PgUp/PgDn, g/G | Page / jump | Page / jump |
| ? or h | Help | Help |
| / | Search | Search |
| f | Only sites that need attention (`a` works too) | Only sites that need attention |
| s | Change the order | Change the order |
| r | Read the files again | Read the files again |
| q | Quit | Quit |
| e | — | Enable a site |
| d | — | Disable a site |
| t | — | Run `nginx -t` |
| R | — | Reload nginx |

## What ngxsee reads

The main file (or `nginx.conf` in the directory you give) and every file it includes, with globs such as `include sites-enabled/*;`, relative to the nginx prefix (the directory of the main file). It also lists the names in `sites-available` next to it. It reads the certificate files named by `ssl_certificate`, including a certificate set at `http` level that a server inherits. For the logs it only asks whether the file and its directory exist; a log is never opened, so its content is never read. Nothing else is opened.

Limits keep a broken or hostile configuration from running away: 5 MiB per file, 2000 files, include depth 10.

## Limitations

- Linux only.
- `--manage` enables and disables sites only through links in `sites-enabled` (the Debian and Ubuntu layout). It does not edit server blocks, certificates or `conf.d/`.
- In Docker mode it reads the copies of the files that the container mounts from this machine. Files that exist only inside the image (such as `/etc/nginx/mime.types`) are not read; ngxsee says so in a note.
- It reads the files; it does not ask nginx. It does not know whether nginx is running, which configuration it loaded, or whether it accepts it. Use `nginx -t` for that.
- Paths with variables (`ssl_certificate /etc/ssl/$host.crt;`) are not followed. Logs are the same: relative paths and paths with variables are not checked, and neither are `off`, `stderr`, `syslog:`, `memory:` and `/dev/...`.
- A log directory is looked up on this machine. If you read a copy of a configuration made for another server, its log directories may be missing here, and ngxsee will warn about them.
- It does not check that a certificate chain is trusted, only the leaf: its dates and its names.
- Certificates and configuration are often readable only by root. Without `sudo` it says what it could not read.
- Certificates that nginx loads from somewhere else (`ssl_certificate data:...`, `ssl_certificate_cache`, a Kubernetes secret) are not seen.
- Configurations built from many `map`/`if`/`set` tricks can route in ways a static reading does not show. The backends it lists are the ones written in the file.

See [SECURITY.md](SECURITY.md) to report a problem.

## Verifying a download

`install.sh` checks the SHA256 of the archive against `checksums.txt` for you. For a manual download, `checksums.txt` is signed with cosign by the release workflow. Download `checksums.txt`, `checksums.txt.sigstore.json` and your file into one directory, then:

```sh
cosign verify-blob \
  --certificate-identity 'https://github.com/ttysee/.github/.github/workflows/release-go.yml@refs/heads/main' \
  --certificate-github-workflow-repository 'ttysee/ngxsee' \
  --certificate-github-workflow-ref 'refs/tags/v0.1.0' \
  --certificate-oidc-issuer 'https://token.actions.githubusercontent.com' \
  --bundle checksums.txt.sigstore.json checksums.txt
sha256sum --check --ignore-missing checksums.txt
```

Use the tag of the release you downloaded in place of `v0.1.0`. Releases are built by the shared ttysee release workflow, so the signing identity is that workflow; the two `--certificate-github-workflow-*` options check that it ran for this repository and this tag. Older releases were signed by the repository's own workflow: if the command fails for one of those, use `--certificate-identity 'https://github.com/ttysee/ngxsee/.github/workflows/release.yml@refs/tags/<tag>'` without the two `--certificate-github-workflow-*` lines. `apt` does not check a `.deb` installed from a file, so this is the check that covers it. Releases up to 0.1.1 were signed while the project was at `see-tools/ngxsee`: for those, use that path in `--certificate-identity`.

## Development

```sh
make check
make cover
```

`make integration` enables and disables a site with a real `nginx -t`, and checks that a site nginx refuses is undone (needs root and nginx). CI runs it too.

The other tests use temporary configurations, generated certificates and a fake nginx; they need no root and no nginx.

## Part of ttysee

ngxsee is one of the [ttysee](https://ttysee.de) tools: small terminal UIs that show the state of a
service on a Linux server and change nothing unless you say so. Each tool
answers one question, reads by default, runs no background service and makes
no network connections of its own.

See also: [wgsee](https://github.com/ttysee/wgsee) (WireGuard) · [ngxsee](https://github.com/ttysee/ngxsee) (nginx) · [ttysee.de](https://ttysee.de)

## License

[MIT](LICENSE)

---

nginx is a trademark of F5, Inc. ngxsee is an independent project and is not affiliated with or endorsed by F5 or the nginx project.
