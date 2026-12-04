---
layout: default
title: "Deploying a Go app to AWS EC2 with rootless Podman and Traefik"
description: From an empty EC2 instance to HTTPS on a free domain, without Docker, and with an eye on k3s.
series: movie-watcher · Part 1
date: 2026-12-05
tags: [AWS EC2, Podman, Traefik, Let's Encrypt, DuckDNS, systemd]
---

The goal for this part: put [movie-watcher](https://github.com/callmenguyen/movie-watcher), a Go app backed by Postgres and Redis, on a single EC2 instance and serve it at `https://movie-watcher.duckdns.org`. No Docker, no paid domain, and every tool picked so that the move to k3s in part 2 throws away as little as possible.

## Architecture

```
Browser
   │  https://movie-watcher.duckdns.org
   ▼
DuckDNS ──► public IP of the EC2 instance (Amazon Linux 2023, arm64)
                 │ :80 / :443
                 ▼
          Traefik (container) ── watches podman.socket for containers
                 │ :8080 on the compose network
                 ▼
          Go app ──► Postgres 15, Redis 7

  Everything runs as rootless Podman under ec2-user
```

| Piece | Choice | Why |
| --- | --- | --- |
| Server | EC2, Amazon Linux 2023, arm64 (Graviton) | Cheap, and the same architecture as my M2 laptop, so images built at home run unchanged |
| Containers | Rootless Podman + podman-compose | No root daemon; the existing `docker-compose.yml` still works |
| Domain | DuckDNS | Free, with an HTTP API for updating the IP |
| Reverse proxy + TLS | Traefik v3 | Gets Let's Encrypt certificates on its own, and k3s ships Traefik as its ingress, so I learn it once and use it twice |

## 1. The EC2 instance

In the AWS console I launched Amazon Linux 2023 for arm64 on a `t4g` instance. arm64 because my machine is an M2 MacBook: anything I build locally runs on the server as is, with no `amd64` emulation.

The security group opens only what is needed:

| Port | Source | For |
| --- | --- | --- |
| 22 | My IP | SSH |
| 80 | 0.0.0.0/0 | Let's Encrypt challenge, redirect to HTTPS |
| 443 | 0.0.0.0/0 | The site |

Postgres (5432) and Redis (6379) are never exposed.

I chose **not to use an Elastic IP**. The auto-assigned public IP survives reboots but changes every time the instance is stopped and started again, so something has to keep DuckDNS up to date (section 5).

## 2. SSH key

Generate a key locally, import the public half in EC2 (Key Pairs → Import key pair), and give it a short alias in `~/.ssh/config`:

```bash
ssh-keygen -t ed25519 -C "ec2-movie" -f ~/.ssh/aws-movie
```

```
Host movie
    HostName movie-watcher.duckdns.org
    User ec2-user
    IdentityFile ~/.ssh/aws-movie
    IdentitiesOnly yes
```

From then on it is just `ssh movie`. `IdentitiesOnly yes` avoids "Too many authentication failures" on a machine with several keys.

## 3. Rootless Podman

Podman is not in Amazon Linux 2023's core repositories. It lives in SPAL (Supplementary Packages for Amazon Linux), an extra repository rebuilt from EPEL 9:

```bash
sudo dnf install -y spal-release
sudo dnf install -y podman git
podman --version
```

I installed `podman-compose` with [uv](https://docs.astral.sh/uv/), which keeps it away from the system Python:

```bash
curl -LsSf https://astral.sh/uv/install.sh | sh
source ~/.bashrc
uv tool install podman-compose
```

Podman has no daemon. To make containers behave like services, three more things are needed:

```bash
# Keep ec2-user's services running after logout, and start them at boot
sudo loginctl enable-linger ec2-user

# Restart containers that have "restart: always" after a reboot
systemctl --user enable --now podman-restart.service

# Docker-compatible API; Traefik will read this socket
systemctl --user enable --now podman.socket
```

Without linger, every container dies the moment you close the SSH session. It is the classic rootless Podman surprise.

## 4. Running movie-watcher

```bash
git clone https://github.com/callmenguyen/movie-watcher
cd movie-watcher
```

The `.env` file holds the database password, so I created it under `umask 077` (readable only by me from the first byte) and generated the password with `openssl`:

```bash
umask 077
cat > .env <<EOF
POSTGRES_USER=root
POSTGRES_PASSWORD=$(openssl rand -base64 24 | tr -d '/+=')
POSTGRES_DB=cinema_db
POSTGRES_OUTER_PORT=5432
REDIS_OUTER_PORT=6379
APP_OUTER_PORT=8080
DOMAIN=movie-watcher.duckdns.org
ACME_EMAIL=you@example.com
EOF
chmod 600 .env
umask 022
```

Then build and start:

```bash
podman compose --env-file .env up -d --build
```

The first run hit two problems.

**Short image names.** The compose file says `postgres:15-alpine`, and unlike Docker, Podman does not assume Docker Hub. I added `/etc/containers/registries.conf.d/docker.conf`, but typed `unqualifed` instead of `unqualified-search-registries`, so the file did nothing at all. The reliable fix is the fully qualified name, `docker.io/library/postgres:15-alpine`, or pulling the images first:

```bash
podman pull docker.io/library/postgres:15-alpine
podman pull docker.io/library/redis:7-alpine
```

**Out of memory during the build.** The Go build stage got killed on the small instance. `sudo dmesg | grep -iE "out of memory|killed process"` confirmed it, and 2 GB of swap fixed it:

```bash
sudo dd if=/dev/zero of=/swapfile bs=1M count=2048 status=progress
sudo chmod 600 /swapfile
sudo mkswap /swapfile
sudo swapon /swapfile
echo '/swapfile none swap sw 0 0' | sudo tee -a /etc/fstab
```

After that the build went through, and `curl -i http://localhost:8080` returned the app.

## 5. DuckDNS with a systemd timer

I registered the `movie-watcher` subdomain on [duckdns.org](https://www.duckdns.org), took the token, and wrote a small update script:

```bash
mkdir -p ~/duckdns && cd ~/duckdns
cat > duck.sh <<'EOF'
#!/bin/bash
echo url="https://www.duckdns.org/update?domains=movie-watcher&token=<TOKEN>&ip=" | curl -s -o ~/duckdns/duck.log -K -
EOF
chmod 700 duck.sh
./duck.sh && cat duck.log   # prints OK on success
```

The plan was cron, until `crontab: command not found`: Amazon Linux 2023 does not ship cron. A **systemd user timer** does the same job with nothing to install, and thanks to linger it runs even when nobody is logged in:

```bash
mkdir -p ~/.config/systemd/user

cat > ~/.config/systemd/user/duckdns.service <<'EOF'
[Unit]
Description=Update DuckDNS IP

[Service]
Type=oneshot
ExecStart=%h/duckdns/duck.sh
EOF

cat > ~/.config/systemd/user/duckdns.timer <<'EOF'
[Unit]
Description=Run DuckDNS update every 5 minutes

[Timer]
OnBootSec=1min
OnUnitActiveSec=5min

[Install]
WantedBy=timers.target
EOF

systemctl --user daemon-reload
systemctl --user enable --now duckdns.timer
systemctl --user list-timers | grep duckdns
```

`OnBootSec=1min` is the part cron cannot match: after a stop/start changes the IP, the domain is fixed one minute after boot instead of at the next five-minute tick. Logs are in `journalctl --user -u duckdns.service`.

## 6. From nftables to Traefik

### First version: nftables

To get something on port 80 quickly, the first version used a single nftables NAT rule that forwarded port 80 to the app on 8080:

```
table ip nat {
  chain prerouting {
    type nat hook prerouting priority dstnat; policy accept;
    tcp dport 80 redirect to :8080
  }
}
```

It worked, but nftables operates on packets and knows nothing about HTTP. It cannot terminate TLS, route by hostname or redirect http to https. Going further needed a real reverse proxy.

### Switching to Traefik

I picked Traefik over Caddy or Nginx because k3s uses Traefik as its default ingress. Entrypoints, routers and cert resolvers learned now carry straight over to part 2.

First, the nftables rule has to go. If it stays, outside traffic on port 80 is still redirected to 8080 before Traefik ever sees it, and the Let's Encrypt HTTP challenge fails:

```bash
sudo systemctl disable --now nftables
sudo nft list ruleset   # should print nothing
```

Rootless Podman cannot bind ports below 1024 by default, so allow it from 80 up:

```bash
echo 'net.ipv4.ip_unprivileged_port_start=80' | sudo tee /etc/sysctl.d/99-unprivileged-ports.conf
sudo sysctl --system
```

Traefik joins `docker-compose.yml` as one more service. All of its configuration fits in `command`, so there is no separate config file:

```yaml
  traefik:
    image: docker.io/library/traefik:v3.6
    container_name: cinema_traefik
    restart: always
    security_opt:
      - label=disable          # let the container read the socket when SELinux is enforcing
    command:
      - --providers.docker=true
      - --providers.docker.exposedbydefault=false
      - --entrypoints.web.address=:80
      - --entrypoints.web.http.redirections.entrypoint.to=websecure
      - --entrypoints.web.http.redirections.entrypoint.scheme=https
      - --entrypoints.websecure.address=:443
      - --certificatesresolvers.le.acme.email=${ACME_EMAIL}
      - --certificatesresolvers.le.acme.storage=/letsencrypt/acme.json
      - --certificatesresolvers.le.acme.httpchallenge.entrypoint=web
    ports:
      - "80:80"
      - "443:443"
    volumes:
      - /run/user/1000/podman/podman.sock:/var/run/docker.sock:ro
      - letsencrypt:/letsencrypt
```

The interesting line is the socket mount. Traefik believes it is talking to Docker, but the socket is the `podman.socket` of `ec2-user` (UID 1000; check with `id -u`). It is mounted read-only, and because Podman is rootless, even a compromised Traefik gets no root on the host.

The `app` service drops its `ports:` (Traefik reaches it over the compose network) and declares its route with labels:

```yaml
    labels:
      - traefik.enable=true
      - traefik.http.routers.app.rule=Host(`${DOMAIN}`)
      - traefik.http.routers.app.entrypoints=websecure
      - traefik.http.routers.app.tls.certresolver=le
      - traefik.http.services.app.loadbalancer.server.port=8080
```

Restart and check:

```bash
podman compose --env-file .env up -d
podman logs -f cinema_traefik
curl -I http://movie-watcher.duckdns.org    # redirect to https
curl -I https://movie-watcher.duckdns.org   # 200 OK
```

The certificate lives in the `letsencrypt` volume (`acme.json`), not in the repository, and Traefik renews it by itself.

## 7. Things that bit me

| Symptom | Cause | Fix |
| --- | --- | --- |
| `short-name ... did not resolve` | Podman does not default to Docker Hub | Use `docker.io/library/...` names |
| registries.conf has no effect | Typo: `unqualifed` | Check the spelling, or skip it and use full names |
| Build gets killed | Out of memory | Add 2 GB of swap |
| `crontab: command not found` | No cron on Amazon Linux 2023 | Use a systemd timer |
| Containers stop after logout | Linger not enabled | `sudo loginctl enable-linger ec2-user` |
| `rootlessport cannot expose privileged port 80` | Rootless cannot bind low ports | sysctl `ip_unprivileged_port_start=80` |
| Traefik gets no certificate | The old nftables rule still diverts port 80 | `sudo systemctl disable --now nftables` |

My quick health check for the server:

{% raw %}
```bash
podman ps --format '{{.Names}}  {{.Image}}  {{.Status}}'
systemctl --user list-unit-files | grep -i podman
loginctl show-user ec2-user | grep Linger
systemctl --user list-timers
```
{% endraw %}

And one lesson that is not about servers: write things down while you do them. I lost the chat where I worked through the first setup and had to rebuild it from the server's shell history. `history | tail -100` recovered almost everything, and it also proved my memory wrong: I was sure the first version used Traefik, when it was nftables all along.

## 8. What's next

Two loose ends before part 2:

- Postgres and Redis are still published on `0.0.0.0`. The security group blocks them, but they should bind to `127.0.0.1` or lose their `ports:` entirely.
- `podman-restart.service` only restarts containers marked `restart: always`. Right now that is only Traefik, so `postgres`, `redis` and `app` need it too for the whole stack to come back after a reboot.

**Part 2** moves everything to k3s: compose turns into Deployments, a StatefulSet and Services, `.env` into a Secret, the Traefik labels into an Ingress, and images go to GHCR, because k3s runs its own containerd and cannot see Podman's images.
