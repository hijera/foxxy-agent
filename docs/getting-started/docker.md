# Docker

Run FoxxyCode as **`foxxycode serve`** inside a minimal **`scratch`** image. The default image ships the embedded web UI (**`ui`** build tag), OpenAI-compatible REST (**`http`**), scheduler (**`scheduler`**), long-term memory (**`memory`**), the console (**`cli`**), browser tools (**`browser`**), the messenger gateways (**`gateway`**), the swarm relay (**`swarm`**) and the Prometheus exporter (**`metrics`**).

Related files:

- [`Dockerfile`](../../Dockerfile) - multi-stage build (**Node** UI bundle, **Go** binary, **`scratch`** runtime)
- [`docker-compose.yml`](../../docker-compose.yml) - run **`ghcr.io/hijera/foxxy-agent`** (default **`docker compose`**)
- [`docker-compose.dev.yml`](../../docker-compose.dev.yml) - build from source, publish port **12345**, volumes
- [`.dockerignore`](../../.dockerignore) - keeps context small; never commit **`config.yaml`** with secrets
- [`examples/httpserver/docker.sh`](../../examples/httpserver/docker.sh) - automated smoke test

Published images: **[foxxy-agent on GHCR](https://github.com/hijera/foxxy-agent/pkgs/container/foxxy-agent)** (`ghcr.io/hijera/foxxy-agent`). CI builds **multi-arch** manifests (**`linux/amd64`**, **`linux/arm64`**) on SemVer tags and pushes floating aliases (**`latest`**, **`MAJOR.MINOR`**, **`MAJOR`**) when appropriate - see [`.github/workflows/docker-build-push.yaml`](../../.github/workflows/docker-build-push.yaml).

On Apple Silicon or arm64 Linux hosts, pull the image as usual; Docker selects **`arm64`** automatically, and that variant carries an **`aarch64`** binary, which CI reads out of the image before it pushes (see [Checking the platforms of the image](#checking-the-platforms-of-the-image)). To pin a platform explicitly:

```bash
docker pull --platform linux/arm64 ghcr.io/hijera/foxxy-agent:latest
docker pull --platform linux/amd64 ghcr.io/hijera/foxxy-agent:latest
```

General build instructions without Docker - **[docs/contributing/build.md](../contributing/build.md)**.

## Prerequisites

- **Docker** with **Compose V2** (**`docker compose`**, not only legacy **`docker-compose`**)
- A **`config.yaml`** you mount read-only into the container (start from **`config.example.yaml`**). Do not commit secrets.
- For the web UI, a browser on the machine that can reach the published host port (default **12345**)
- To build the image from the [`Dockerfile`](../../Dockerfile) (**`docker-compose.dev.yml`**, **`make check-image`**), **BuildKit**: Docker Engine **23** or newer with the **`buildx`** plugin (**`docker buildx version`** answers), which Docker's own packages and Docker Desktop carry; Debian's and Ubuntu's **`docker.io`** needs **`docker-buildx`** installed next to it. The build stages run on **`$BUILDPLATFORM`**, which only BuildKit sets, so the legacy builder stops at the first **`FROM`** with **`failed to parse platform`**

## Docker Compose

Compose is the recommended way to run the published GHCR image or a locally built one. Both files define a **single service** named **`foxxycode`** - no database or Redis sidecar. The process is **`foxxycode serve`** bound to **`0.0.0.0:12345`** inside the container; Compose maps that port to the host.

| File | When to use |
|------|-------------|
| [`docker-compose.yml`](../../docker-compose.yml) | Pull a release from GHCR (**`docker compose pull`**) - day-to-day and production-like runs without building on the host |
| [`docker-compose.dev.yml`](../../docker-compose.dev.yml) | **`build:`** from the repo [`Dockerfile`](../../Dockerfile) - hacking on FoxxyCode, reproducing CI, or running **`examples/httpserver/docker.sh`** |

Compose V2 merges an optional **`docker-compose.override.yml`** in the same directory (git-ignored by convention) so you can pin an image tag, change ports, or add **`environment`** without editing the tracked file.

### What the `foxxycode` service runs

| Setting | Default compose | Dev compose |
|---------|-----------------|-------------|
| **Image** | **`${FOXXYCODE_IMAGE:-ghcr.io/hijera/foxxy-agent:latest}`** | **`foxxy-agent:${FOXXYCODE_VERSION:-dev}`** (built locally) |
| **Command** | Image **`CMD`**: **`serve -H 0.0.0.0 -P 12345`**, overridable with **`FOXXYCODE_COMMAND`** | Same |
| **Published port** | **`${FOXXYCODE_HTTP_PORT:-12345}:12345`** | Same |
| **Working dir** | **`/workspace`** (**`FOXXYCODE_CWD`**) | Same |

**Healthcheck** - **`foxxycode --version`** every 5s (container "healthy" once the binary responds; HTTP readiness is separate - use **`curl /v1/models`** after **`up`**).

**Logging** - **`json-file`** driver with **`max-size: 100k`** per file to avoid unbounded log growth on long-lived hosts.

### Host paths and environment

Bind mounts (override host paths with env vars before **`up`**):

| Host (default) | Container | Variable |
|----------------|-------------|----------|
| **`./config.yaml`** | **`/home/user/.foxxycode/config.yaml`** (read-only) | **`FOXXYCODE_CONFIG`** |
| **`./workspace`** | **`/workspace`** | **`FOXXYCODE_CWD`** |
| **`./foxxycode_home`** | **`/home/user/.foxxycode`** | **`FOXXYCODE_HOME`** |

Fixed inside the container (set by compose **`environment`**):

| Variable | Value | Role |
|----------|-------|------|
| **`FOXXYCODE_CONFIG`** | **`/home/user/.foxxycode/config.yaml`** | Points the loader at the mounted file; the image alone sets **`/home/user/.foxxycode.yaml`**, outside the home volume |
| **`FOXXYCODE_HOME`** | **`/home/user/.foxxycode`** | Sessions, skills, scheduler store |
| **`FOXXYCODE_CWD`** | **`/workspace`** | Default cwd for new sessions and tool paths |

Provider keys can be injected from the host shell (optional, empty if unset):

- **`OPENAI_API_KEY`**, **`ANTHROPIC_API_KEY`**, **`DEEPSEEK_API_KEY`**

Prefer mounting secrets via config or your orchestrator; do not commit real keys.

### The container user

The image runs FoxxyCode as an unprivileged user, uid and gid **1000**, never as root. That is the first user of most Linux desktops, so the folders Compose mounts from the current directory stay writable for you and for the container alike. When the folders belong to someone else, set **`FOXXYCODE_UID`** and **`FOXXYCODE_GID`** for Compose (the service sets **`user: "${FOXXYCODE_UID:-1000}:${FOXXYCODE_GID:-1000}"`**), or pass **`--user`** to **`docker run`**:

```bash
FOXXYCODE_UID=$(id -u) FOXXYCODE_GID=$(id -g) docker compose up -d
```

Images before this change ran as root, so a home they wrote is owned by root and the unprivileged process cannot write it. Give the folders to the user once, then start the new image:

```bash
sudo chown -R 1000:1000 foxxycode_home workspace
```

The image checks its health the way Compose does, by starting the binary (**`HEALTHCHECK`** **`/bin/foxxycode --version`**): a scratch image has no shell or HTTP client to ask the server itself.

### Compose commands

**Published image** (from repo root or any directory where you keep **`config.yaml`**, **`workspace/`**, **`foxxycode_home/`**):

```bash
docker compose pull
docker compose up -d
docker compose ps
docker compose logs -f foxxycode
curl -sS http://127.0.0.1:12345/v1/models | head
docker compose restart foxxycode
docker compose down
```

Pin a GHCR tag without editing YAML:

```bash
export FOXXYCODE_IMAGE=ghcr.io/hijera/foxxy-agent:0.2.0
docker compose pull
docker compose up -d
```

Change only the host port:

```bash
export FOXXYCODE_HTTP_PORT=8080
docker compose up -d
# UI: http://127.0.0.1:8080/
```

**Build from source** (dev compose file):

```bash
docker compose -f docker-compose.dev.yml build foxxycode
docker compose -f docker-compose.dev.yml up -d --build
docker compose -f docker-compose.dev.yml logs -f foxxycode
docker compose -f docker-compose.dev.yml down
```

Optional build args on the dev file:

```bash
export FOXXYCODE_VERSION="$(git describe --tags --dirty 2>/dev/null || echo dev)"
export FOXXYCODE_BUILD_TAGS="http,scheduler,ui,memory,gateway"
docker compose -f docker-compose.dev.yml build foxxycode
```

**`FOXXYCODE_BUILD_TAGS`** must stay comma-separated with **no spaces**, matching **`go build -tags=`**. The dev file defaults to **`http,scheduler,ui,memory,gateway,swarm`** so the built image can run the messenger gateway and the swarm relay; drop either to trim it. The [`Dockerfile`](../../Dockerfile) on its own builds the full set (see [What the image contains by default](#what-the-image-contains-by-default)) - add **`cli,browser`** to the dev image if you also want the console TUI and the browser tools.

### Run another mode (messenger gateway)

Both compose files run **`foxxycode serve`** by default. Override the subcommand with **`FOXXYCODE_COMMAND`** (shell-split into args) to run any other mode - for the [messenger gateway](../surfaces/gateway.md):

```bash
# Build from source: the dev image already includes the `gateway` tag.
export TELEGRAM_BOT_TOKEN="<bot-token>"          # or leave in $FOXXYCODE_HOME/.env
export FOXXYCODE_COMMAND="gateway --cwd /workspace"
docker compose -f docker-compose.dev.yml up -d --build
docker compose -f docker-compose.dev.yml logs -f foxxycode   # expect: "telegram bot connected"
```

Notes:

- The **published GHCR image carries every surface** (CI [`docker-build-push.yaml`](../../.github/workflows/docker-build-push.yaml) sets **`BUILD_TAGS=http,scheduler,ui,memory,cli,browser,gateway,swarm,metrics`**), so the default **`serve`** command runs whichever of them the mounted **`config.yaml`** enables, and **`FOXXYCODE_COMMAND=gateway`** works against it without a custom build.
- The bot token is read from **`TELEGRAM_BOT_TOKEN`** (passed through by both compose files) or **`$FOXXYCODE_HOME/.env`**; keep it out of git.
- If your **`gateways.telegram.proxy`** points at a host-local proxy (e.g. **`socks5://127.0.0.1:7890`**), it is unreachable from inside the container - use **`host.docker.internal`** or add **`network_mode: host`** in a **`docker-compose.override.yml`**.
- Gateway mode uses no inbound port (Telegram long-polling); the mapped **`12345`** is simply unused.

### Override example

Create **`docker-compose.override.yml`** next to **`docker-compose.yml`** (Compose loads it automatically):

```yaml
services:
  foxxycode:
    image: ghcr.io/hijera/foxxy-agent:0.2.0
    ports:
      - "8080:12345"
    environment:
      OPENAI_API_KEY: ${OPENAI_API_KEY}
```

Use overrides for machine-specific ports, pinned tags, or extra **`environment`** - keep secrets out of git.

### Upgrade and rollback

```bash
export FOXXYCODE_IMAGE=ghcr.io/hijera/foxxy-agent:NEW_TAG
docker compose pull
docker compose up -d
```

Sessions and config on the host (**`./foxxycode_home`**, mounted **`config.yaml`**) survive image swaps. If a new binary fails health checks, inspect **`docker compose logs foxxycode`** and roll back **`FOXXYCODE_IMAGE`** to the previous tag.

## Quick start (Compose + web UI)

From a checkout of this repository (or any folder where you keep **`config.yaml`**, **`workspace/`**, and **`foxxycode_home/`**):

**1. Prepare config and directories**

```bash
cp config.example.yaml config.yaml
mkdir -p workspace foxxycode_home
```

Edit **`config.yaml`**: configure at least one entry under **`providers`** and **`models`**, and set **`agent.model`** to a listed model id. You can leave **`api_key`** empty and pass **`OPENAI_API_KEY`** (or **`NAME_API_KEY`** for provider **`name`**) through compose **`environment`** instead.

Optional: set **`httpserver.host`** to **`0.0.0.0`** and **`httpserver.port`** to **12345** in YAML. The container **`CMD`** already runs **`foxxycode serve -H 0.0.0.0 -P 12345`**, so flags apply even if **`httpserver`** is omitted from the file.

**2. Start FoxxyCode** (published image from GHCR):

```bash
docker compose pull
docker compose up -d
```

**3. Connect with the bundled UI**

Open in a browser on the host (same machine as Docker, unless you forwarded the port):

```text
http://127.0.0.1:12345/
```

What you get:

| URL | Purpose |
|-----|---------|
| **`/`** | Embedded SPA (chat composer, sessions, tools in transcript) |
| **`/#/settings`** | Live **`config.yaml`** editor (**`GET/PUT /foxxycode/config`**) |
| **`/docs/`** | Swagger UI |
| **`/v1/models`** | Model and mode list (also used by the SPA model picker) |

Typical first-time flow in the UI:

1. Confirm the page loads (static assets from **`go:embed`**).
2. In the composer toolbar, select a **backend model** (rows with **`owned_by`** other than **`foxxycode`** come from your YAML **`models`** list).
3. Switch between **agent**, **plan**, **docs**, **ask**, and **debug** mode if needed (session operating profiles; **ask** is read-only).
4. Type a message and send. The UI calls **`POST /v1/responses`** with **`stream: true`** and shows streaming assistant output.
5. Files created or edited by tools land under the mounted workspace (**host `./workspace`** → container **`/workspace`**, **`FOXXYCODE_CWD`**).

Sessions and skills state persist under **`./foxxycode_home`** on the host (**`FOXXYCODE_HOME`** in the container).

**4. Sanity check (optional)**

```bash
curl -sS http://127.0.0.1:12345/v1/models | head
docker compose logs -f foxxycode
```

**Security:** the container runs **`foxxycode serve -H 0.0.0.0`**, which is what makes the mapped port reachable; outside a container the bind default is loopback. Without **`httpserver.auth_token`** (or **`--auth-token`** / **`FOXXYCODE_HTTP_TOKEN`**) the API has no authentication. Treat port **12345** like any admin API - bind to localhost, use a firewall, or put a reverse proxy with TLS and authentication in front for remote access.

For a local **`Dockerfile`** build, use **`docker-compose.dev.yml`** - see [Docker Compose](#docker-compose) above.

## What the image contains by default

**`Dockerfile`** **`ARG BUILD_TAGS`** defaults to **`http,scheduler,ui,memory,gateway,cli,browser,swarm,metrics`** (comma-separated, same meaning as **`go build -tags=`**), the set the release binaries carry.

- **`http`** - **`foxxycode serve`** and REST gateway (see **[docs/reference/http-api.md](../reference/http-api.md)**).
- **`ui`** - embedded SPA on **`/`** (needs **`http`**).
- **`scheduler`** - scheduler subsystem (**[docs/operate/scheduler.md](../operate/scheduler.md)**).
- **`memory`** - the long-term memory subagent and the session memory REST (**[external/memory/README.md](../../external/memory/README.md)**); toggle runtime behavior via **`memory.enable`**.
- **`gateway`** - the Telegram and Pachca bots (**[docs/surfaces/gateway.md](../surfaces/gateway.md)**), each under its own **`enable`** key.
- **`browser`** - interactive browser tools (**[docs/features/browser-tool.md](../features/browser-tool.md)**), off until **`browser.enable`** is set. **The image ships no Chrome**, so the first tool call that needs a browser fails to launch one: derive an image that installs Chromium and point **`browser.executable_path`** at it, or run the tool outside Docker.
- **`cli`** - the interactive console (**[docs/surfaces/console.md](../surfaces/console.md)**), for **`docker run -it ... foxxycode`**.
- **`swarm`** - the relay that aggregates nodes (**[docs/operate/swarm.md](../operate/swarm.md)**), under **`swarm.enable`**.
- **`metrics`** - the Prometheus exporter (**[docs/operate/monitoring.md](../operate/monitoring.md)**), off until **`metrics.enable`** is set. It listens on loopback, which a published container port cannot reach: to scrape it from outside the container, set **`metrics.host`** to **`0.0.0.0`** together with **`metrics.token`**, and publish **`metrics.port`** (12347 by default).

To build an image **without** memory or the embedded UI, override **`BUILD_TAGS`** (for example **`http,scheduler,ui`** or **`http,scheduler`**) via **`docker compose` `args`** or **`docker build --build-arg`**.

Volume and environment details for Compose are in [Docker Compose](#docker-compose). On a bare-metal install without **`FOXXYCODE_CONFIG`**, the loader prefers **`$FOXXYCODE_HOME/config.yaml`** (see **`docs/getting-started/configuration.md`**).

## How the Dockerfile stages work

1. **`ui-builder` (Node)** - runs **`npm ci`** and **`npm run build:go`** under **`external/ui`**, producing the static bundle copied into the Go tree for **`go:embed`** when **`ui`** is in **`BUILD_TAGS`**. It runs on the build platform (**`FROM --platform=$BUILDPLATFORM`**): the bundle is the same for every platform, so a multi-arch build makes it once and natively.
2. **`build` (Go)** - runs on the build platform too and cross-compiles: **`CGO_ENABLED=0`**, **`GOOS`/`GOARCH`** from BuildKit **`TARGETOS`/`TARGETARCH`** (CI builds **`linux/amd64`** and **`linux/arm64`**), **`go build -tags="$BUILD_TAGS"`** with **`-trimpath`** and **`-ldflags "-s -w -X ...Version=..."`**, writes **`/out/foxxycode`**, copies **`ca-certificates.crt`** for HTTPS clients. **`TARGETOS`** and **`TARGETARCH`** are declared without a default on purpose: a default replaces the value BuildKit passes, and the **`linux/arm64`** image shipped an **x86-64** binary that way (upstream [issue #482](https://github.com/coddy-project/coddy-agent/issues/482)).
3. **`scratch`** - only the binary, the CA bundle and the folders the user writes (**`/home/user`**, **`/workspace`**, **`/tmp`**, owned by **1000:1000**); **`USER 1000:1000`**, **`HEALTHCHECK`** **`/bin/foxxycode --version`**, **`ENTRYPOINT`** **`/bin/foxxycode`**, default **`CMD`** **`serve -H 0.0.0.0 -P 12345`** ([The container user](#the-container-user)). Marketplace sync and plugin installation do not need `/tmp` or a Git executable: remote staging is kept under the writable `${FOXXYCODE_HOME}/tmp` directory, and Git sources fall back to go-git. HTTPS and `file://` sources work in that path; SSH sources need an authentication mechanism go-git can use in the container.

## Checking the platforms of the image

Docker labels each variant of a multi-arch image with the platform it was asked for, whatever the binary inside is, and a host with **`qemu-user-static`** even runs a binary of the wrong architecture. Only the binary's own ELF header tells which platform it is for, and that is what the check reads:

```bash
make check-image
make check-image IMAGE_PLATFORMS=linux/arm64
```

**`make check-image`** ([`scripts/check-image.sh`](../../scripts/check-image.sh)) builds the image for every platform in **`IMAGE_PLATFORMS`** (default **`linux/amd64,linux/arm64`**, what the release pushes), one platform at a time, exports each filesystem to **`dist/image/<os>_<arch>/`**, and fails unless **`/bin/foxxycode`** there is a binary of that platform. The binary of the host's own platform is also run and must print the version it was built with. It needs Docker with **`buildx`** and nothing else: the build stages run natively and cross-compile, so an **amd64** host builds the **arm64** variant without emulation, and the plain **`docker`** driver will do. The **Docker image** job of every pull request runs the same script, and the release workflow runs it before it pushes.

Without Docker, **`make test`** holds the same thing on the Dockerfile itself: [`features/docker_image_platforms.feature`](../../features/docker_image_platforms.feature) reads it the way BuildKit resolves its platform arguments and fails when the Go stage would compile for another platform than the one being built, or would run under emulation.

## Automated smoke test

```bash
./examples/httpserver/docker.sh
```

The script builds a temporary **`config.yaml`**, brings up **`foxxycode`** with **`docker-compose.dev.yml`**, waits for **`/v1/models`**, then runs **`examples/httpserver/http_smoke_gateway.py`**.
