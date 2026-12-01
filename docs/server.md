# Running TailLAN on a server

TailLAN runs fully from the command line: no window, no browser, nothing to click. Use it to share a dedicated game server on a home server, a VPS, a NAS or a Raspberry Pi, over SSH, as a service, in Docker or on Kubernetes. Friends still join with an invite code, and nothing needs a port opened or forwarded.

- [The short version](#the-short-version)
- [Quick start over SSH](#quick-start-over-ssh)
- [What your friends do](#what-your-friends-do)
- [Managing a running game](#managing-a-running-game)
- [Settings and environment variables](#settings-and-environment-variables)
- [Choosing a setup](#choosing-a-setup)
- [Docker](#docker)
- [Kubernetes](#kubernetes)
- [systemd](#systemd)
- [Several games on one server](#several-games-on-one-server)
- [The app's window on a headless server](#the-apps-window-on-a-headless-server)
- [Scripts and automation](#scripts-and-automation)
- [Security on a server](#security-on-a-server)
- [Troubleshooting](#troubleshooting)

```
  Server (VPS, NAS, container...)                      Friend's PC
 ┌───────────────────────────────────┐               ┌──────────────────┐
 │ game server :2456/udp             │               │ game client      │
 │        ▲                          │   encrypted   │ connects to      │
 │        │ 127.0.0.1, a LAN IP,     │    tunnel     │ 127.0.0.1:2456   │
 │        │ or a container name      │               │        │         │
 │ taillan host valheim --keep ◀─────┼───────────────┼── TailLAN (join) │
 │   ▲                               │  outbound     └──────────────────┘
 │   └─ taillan status / kick / stop │  only
 └───────────────────────────────────┘
```

## The short version

Pick the line that matches where your game server runs. Each one ends with an invite code to send your friends.

| Your game server runs... | Do this |
|--------------------------|---------|
| on a Linux box you SSH into | `curl -fsSL https://raw.githubusercontent.com/LaneBirmingham/taillan/main/install.sh \| sh`, then `taillan host valheim --keep` |
| ...and should share at every boot | `taillan service install valheim` ([systemd](#systemd)) |
| in Docker Compose | Add the short [`taillan` service](#docker) to your Compose file, then `docker compose logs taillan` |
| in Kubernetes | Add the [sidecar container](#kubernetes), then `kubectl exec ... -- taillan invite` |
| on another machine on your LAN | Any of the above, with `--target <its IP>` (`TAILLAN_TARGET`) |

Not sure of the game's id? `taillan games` lists them, and plain `taillan host` offers the game servers it finds running on the machine.

## Quick start over SSH

```sh
ssh my-server
curl -fsSL https://raw.githubusercontent.com/LaneBirmingham/taillan/main/install.sh | sh
taillan host valheim --keep
```

The installer picks the build for the machine (64-bit Linux or macOS, on x86 or ARM; 32-bit systems aren't supported), checks it against the release's checksums and puts it in `~/.local/bin`, with no root. If `taillan` isn't found afterwards, it tells you the line that adds that folder to your `PATH`. To do it by hand instead, download `taillan-linux-amd64` (or `-arm64`) from the [latest release](https://github.com/LaneBirmingham/taillan/releases/latest) and `chmod +x` it.

Start the game's dedicated server first (or after: TailLAN shows whether it's running). `taillan host` prints the invite code; send it to your friends privately. `--keep` gives you the same code every time, so a regular group only needs it once. Friends see your login name as the host; `taillan name "Lane's server"` changes it.

With no game given, `taillan host` looks at what's listening on the machine and offers the game servers it recognises:

```
$ taillan host --keep
Found a game server running here: Valheim (2456-2457/udp)
Share it? [Y/n]
```

Closing the SSH session stops sharing, and friends are told the game ended. To keep it running after you log out, and start it at boot, make it a [service](#systemd) with one command: `taillan service install valheim`. `tmux`, `screen` or `nohup taillan host valheim --keep &` work too.

TailLAN needs no root, no ports opened and no firewall changes: it only makes outbound connections. Run `taillan doctor` to check the server's network.

## What your friends do

Send them the message from `taillan invite --message` (the app's **Copy invite message** button makes the same one). It says where to get TailLAN, and has the code:

1. They download TailLAN: one file on Windows, one pasted line on a Mac or Linux. No account, nothing to install.
2. They copy your message and open TailLAN. It finds the invite on their clipboard, and they click **Join game**.
3. In the game, they connect to the address TailLAN shows.

With a kept code (`--keep`, a service, or the container image), their TailLAN remembers your game: from then on they open it and click **Join** under *Play again*. If your server is off at the time, their TailLAN waits and connects when it comes back.

## Managing a running game

From any terminal on the same machine, as the same user (another SSH session, `docker exec`, `kubectl exec`):

| Command | What it does |
|---------|--------------|
| `taillan status` | The game, whether its server is running, the room, and who's connected (direct or relayed, ping). Exits 0 while sharing. |
| `taillan status --json` | The same as JSON, for scripts. It includes the invite code. |
| `taillan invite` | Print the invite code. `--message` prints a ready-to-send message for friends. |
| `taillan lock` | Stop new friends joining with the invite. Friends already here can reconnect. |
| `taillan unlock` | Let anyone with the invite join again. |
| `taillan kick <name>` | Remove a friend. This also locks the room, since anyone with the invite could come back under a new identity. |
| `taillan stop` | Stop sharing (or leave a game you joined). `--all` stops everything. |
| `taillan name [new name]` | Show or change the name friends see. |
| `taillan retire <game>` | Retire a kept invite code: next time you share that game, it gets a new one. |
| `taillan service install <game>` | Share a game at every boot ([systemd](#systemd)). `remove` undoes it, `list` shows them. |

These work the same whether the game was started with `taillan host`, from the app's window, as a service or in a container. If several games are running, say which with `--game <id>` (or the process ID): `taillan kick sam --game valheim`.

In a container, `taillan stop` ends the container's main process, so a restart policy (`restart: unless-stopped`, or any Kubernetes Deployment) starts sharing again straight away, with the same kept code. To stop sharing for good, stop the container instead: `docker compose stop taillan`, `docker stop`, or `kubectl scale deploy/<name> --replicas=0`. In the [sidecar](#sidecar-sharing-the-network) setup, stop the game server too.

## Settings and environment variables

Everything `taillan host` needs fits on its command line:

```sh
taillan host valheim                              # a built-in game (taillan games lists them)
taillan host "7777/udp, 27015/tcp" --name "Space Game"   # any game, by its ports
taillan host minecraft-java --target 192.168.1.20 # the server runs on another machine
taillan host minecraft-java --port 25566          # the server listens on a different port
taillan host satisfactory --port 15777,8889       # ... per port group, in order
taillan host valheim --extra 64738                # share a voice server too
```

Every flag of `host`, `join` and `ui` can also be set with an environment variable: `TAILLAN_` and the flag name in capitals, with dashes as underscores. Flags on the command line win. That's handy in container images, Compose files and systemd units:

| Variable | Flag | Meaning |
|----------|------|---------|
| `TAILLAN_GAME` | *(argument)* | The game id, or ports like `7777/udp`. |
| `TAILLAN_TARGET` | `--target` | Where the game server runs: `127.0.0.1` (default), another device's IP, or a host name such as a container's service name (looked up each time a friend connects). |
| `TAILLAN_PORT` | `--port` | Where the server listens, if not on the game's usual port. One port, or one per port group: `7777,8888`. |
| `TAILLAN_KEEP` | `--keep` | `1`/`true`/`yes`: the same invite code every time. The key is saved in `$TAILLAN_HOME/keys`. The container image sets it; `0` turns it off. |
| `TAILLAN_DISPLAY_NAME` | `--display-name` | The name friends see, for this run. `taillan name` saves one for good. |
| `TAILLAN_INVITE_FILE` | `--invite-file` | Also write the invite code to this file (only you can read it). Removed when sharing stops. |
| `TAILLAN_PRINT_INVITE` | `--print-invite` | `false` keeps the invite code out of the output, and so out of logs. |
| `TAILLAN_NAME` | `--name` | The game's name when sharing by ports. |
| `TAILLAN_EXTRA` | `--extra` | Extra ports to share along with the game. |
| `TAILLAN_INVITE` | *(argument)* | For `taillan join`: the invite code. |
| `TAILLAN_ALLOW_LAN` | `--allow-lan` | For `taillan join`: let other LAN devices use ports the game marks for LAN play. |
| `TAILLAN_HOME` | | Where TailLAN keeps its state (below). |

TailLAN keeps a little state in its config folder (`~/.config/taillan` on Linux, or `$TAILLAN_HOME`):

| | |
|-|-|
| `settings.json` | Your name, and this machine's identity for joining. |
| `keys/` | Kept invite keys (`--keep`). Secret: anyone with one can pose as your game. |
| `recent.json` | Games this machine joined with a kept invite, for joining again. Secret: it holds their invite codes. |
| `<game>.env` | A [service](#systemd)'s settings, if it has any. |
| `games/` | Your own game files (`taillan game dir`). Add games there to share them by name. |
| `run/` | How `taillan status` and friends reach running sessions. Removed on exit. |

If a game you want isn't built in, either share it by ports or drop a [game file](adding-a-game.md) into `games/`.

## Choosing a setup

| Setup | Use it when | `--target` | Server check |
|-------|-------------|------------|--------------|
| [Same machine](#quick-start-over-ssh) | The game server runs on the box you SSH into. | default | ✓ |
| [Another LAN device](#another-device-on-the-lan) | A Pi or NAS shares a server on a gaming PC. | that device's IP | – |
| [Docker, same network](#same-network---target) | The simplest container setup. Either side can restart. | the service name | – |
| [Docker sidecar](#sidecar-sharing-the-network) | You want the server check, or the server binds 127.0.0.1. | default | ✓ |
| [Docker host networking](#host-networking) | Servers already run on the host or publish their ports. | default | ✓ |
| [Kubernetes](#kubernetes) | A pod runs the server; TailLAN goes next to it. | default | ✓ |
| [systemd](#systemd) | A plain server, started at boot: `taillan service install <game>`. | either | ✓ |

*Server check* means `taillan status` can tell whether the game server is listening. It looks at the local machine's sockets, so it can't see servers on other machines or in other containers' networks; sharing still works there.

### Another device on the LAN

Any always-on machine can share a server running elsewhere on the same network:

```sh
taillan host valheim --target 192.168.1.20 --keep
```

Friends reach only the game's ports on that one address. Give the game server a fixed LAN IP (a DHCP reservation in your router), or use its host name if your network resolves it (`--target gaming-pc.lan`).

## Docker

The image is `ghcr.io/lanebirmingham/taillan` (tags: `latest` and each release, `linux/amd64` and `linux/arm64`). It's built from the [`Dockerfile`](../Dockerfile) in this repository: `docker build -t taillan .` builds it yourself.

In most Compose files this is all it takes: add the service next to your game server, and a `taillan:` line under `volumes:`.

```yaml
  taillan:
    image: ghcr.io/lanebirmingham/taillan:latest
    environment:
      TAILLAN_GAME: valheim            # "taillan games" lists them; or ports like "7777/udp"
      TAILLAN_TARGET: valheim          # your game server's service name
    volumes: [taillan:/data]           # keeps the invite code the same
    restart: unless-stopped
```

Then `docker compose up -d`, and `docker compose logs taillan` shows the invite code (`docker compose exec taillan taillan invite --message` prints a message to send friends). The game server needs no `ports:` for them. The rest of this section is the detail, and the other ways to wire it up.

- Its entrypoint is `taillan` and its default command `host`: set `TAILLAN_GAME=valheim` (and other `TAILLAN_*` variables) and pass nothing, or pass a command and its flags (`docker run ... ghcr.io/lanebirmingham/taillan host valheim`).
- It keeps the same invite code by default (`TAILLAN_KEEP=1` is set in the image), so friends only need it once. `TAILLAN_KEEP=0` gives a new code at every start.
- State lives in `/data`. Mount a volume there, or the invite code changes every time the container is recreated.
- It runs as a non-root user (65532) with no shell. A bind-mounted `/data` must be writable by that user: `sudo chown 65532:65532 ./taillan-data`, or set `user:` to your own IDs.
- It has a health check (`taillan status --quiet`): healthy while sharing.
- Manage it with `docker exec <container> taillan status` (or `invite`, `kick`, ...).
- `docker stop` stops sharing cleanly and tells friends.

### Same network (`--target`)

TailLAN runs as its own service and forwards friends to the game server by its service name. Nothing is shared between the containers, so either can restart or update without affecting the other.

```yaml
services:
  minecraft:
    image: itzg/minecraft-server
    environment:
      EULA: "TRUE"
    volumes: [minecraft:/data]
    restart: unless-stopped

  taillan:
    image: ghcr.io/lanebirmingham/taillan:latest
    environment:
      TAILLAN_GAME: minecraft-java
      TAILLAN_TARGET: minecraft
      TAILLAN_DISPLAY_NAME: "Lane's server"
    volumes: [taillan:/data]
    restart: unless-stopped

volumes:
  minecraft:
  taillan:
```

Full file: [`examples/compose-network.yml`](../examples/compose-network.yml). Get the code from `docker compose logs taillan`, or with `docker compose exec taillan taillan invite`. The game server needs no `ports:` for friends; keep them only if LAN players connect directly.

### Sidecar sharing the network

The game server runs inside TailLAN's network namespace (`network_mode: "service:taillan"`), so TailLAN reaches it on `127.0.0.1`, sees whether it's listening, and works with servers that only listen on localhost.

```yaml
services:
  taillan:
    image: ghcr.io/lanebirmingham/taillan:latest
    environment:
      TAILLAN_GAME: valheim
    volumes: [taillan:/data]
    restart: unless-stopped

  valheim:
    image: ghcr.io/community-valheim-tools/valheim-server
    network_mode: "service:taillan"
    depends_on: [taillan]
    environment:
      SERVER_NAME: "Game night"
      SERVER_PASS: "change-me"
      SERVER_PUBLIC: "false"
    volumes: [valheim-config:/config, valheim-data:/opt/valheim]
    restart: unless-stopped
```

Full file: [`examples/compose-sidecar.yml`](../examples/compose-sidecar.yml).

Why the game joins TailLAN's network and not the other way round: a container that borrows another's network loses it when that one restarts. Game servers restart for updates and crashes far more often than TailLAN does, so the game is the one that borrows. If TailLAN's container restarts (after `taillan stop`, a crash, or a reboot), the game server is left without a network until it restarts too: `docker compose restart valheim`. If TailLAN's container is recreated, `docker compose up -d` recreates the game server too. To let LAN players connect directly, publish the game's ports on the `taillan` service, since that's where the network lives.

### Host networking

With `network_mode: host` (Linux only), TailLAN sees the host's network as if it ran there: game servers on the host, or containers that publish their ports, are on `127.0.0.1`.

```yaml
services:
  taillan:
    image: ghcr.io/lanebirmingham/taillan:latest
    network_mode: host
    environment:
      TAILLAN_GAME: terraria
    volumes: [taillan:/data]
    restart: unless-stopped
volumes:
  taillan:
```

### `docker run`

```sh
docker run -d --name taillan --restart unless-stopped \
  -v taillan:/data -e TAILLAN_DISPLAY_NAME="Lane's server" \
  --add-host host.docker.internal:host-gateway \
  ghcr.io/lanebirmingham/taillan host factorio --target host.docker.internal
docker exec taillan taillan invite
```

This shares a Factorio server running on the Docker host itself (it must listen on all interfaces, which servers usually do). For a server in another container, use `--network container:<name>` instead of `--add-host`, and drop `--target`.

## Kubernetes

Containers in a pod share one network, so TailLAN is a natural sidecar: it reaches the game server on `127.0.0.1`, and either container can restart on its own. No Service, LoadBalancer or Ingress is needed for friends.

```yaml
      containers:
        - name: minecraft
          image: itzg/minecraft-server
          env: [{ name: EULA, value: "TRUE" }]
        - name: taillan
          image: ghcr.io/lanebirmingham/taillan:latest
          env:
            - { name: TAILLAN_GAME, value: "minecraft-java" }
            - { name: TAILLAN_PRINT_INVITE, value: "false" }   # keep the code out of the pod's log
          volumeMounts: [{ name: taillan, mountPath: /data }]
```

Full manifest with volumes, security context and a readiness probe: [`examples/kubernetes.yml`](../examples/kubernetes.yml). Then:

```sh
kubectl exec deploy/minecraft -c taillan -- taillan invite
kubectl exec deploy/minecraft -c taillan -- taillan status
```

Run one replica with the `Recreate` strategy: two pods with the same kept invite would fight over one identity. Keep `/data` on a persistent volume, or the code changes with every new pod. The example sets `enableServiceLinks: false`: if a Service is named `taillan`, Kubernetes otherwise adds variables like `TAILLAN_PORT=tcp://...` to the pod (TailLAN ignores those, but it's tidier without them).

## systemd

A user service needs no root, starts at boot, and restarts if it stops unexpectedly. One command sets it up, starts sharing and prints the invite code:

```sh
taillan service install valheim
```

It takes the flags of `taillan host`, and always keeps the same invite code:

```sh
taillan service install minecraft-java --target 192.168.1.20 --display-name "Lane's server"
taillan service list                  # the games set up this way
taillan service remove valheim        # stop, and don't start again
journalctl --user -u taillan@valheim -f
```

Run `install` again to change a game's flags. `taillan status`, `invite`, `lock` and `kick` work on it like on any session. If it says one more step is needed, that's `sudo loginctl enable-linger <you>`, which lets your services run while you're logged out; most systems allow it without `sudo`, and TailLAN does it for you.

A service shares a saved game, by its id. For a game that isn't built in, save its ports as one first (`taillan game new`).

### By hand

`taillan service install` writes a unit like [`examples/systemd/taillan@.service`](../examples/systemd/taillan@.service), one instance per game, and does this for you:

```sh
mkdir -p ~/.config/systemd/user
cp taillan@.service ~/.config/systemd/user/
systemctl --user daemon-reload
systemctl --user enable --now taillan@valheim
loginctl enable-linger "$USER"        # keep it running when you're logged out
```

Per-game settings go in `~/.config/taillan/<game>.env` (`TAILLAN_TARGET=...`, `TAILLAN_PORT=...`), which the unit reads.

To run it as a system service for a dedicated account instead, use a unit like this, and run `taillan` commands as that account (`sudo -u games taillan status`):

```ini
[Service]
User=games
ExecStart=/usr/local/bin/taillan host valheim --keep
Restart=on-failure
```

TailLAN waits for the network by itself (it retries until the relays answer), so the unit needs no `network-online.target` ordering.

## Several games on one server

Run one `taillan host` per game, each its own process or service. On one machine they share one config folder: each game keeps its own invite key, and the commands above ask which game you mean when there's more than one:

```sh
taillan service install valheim
taillan service install minecraft-java
taillan status
taillan invite --game minecraft-java
taillan stop --all
```

In containers, give each TailLAN container its own `/data` volume, and manage each one with `docker exec` into that container: commands only see sessions in their own container.

Two servers of the same game work too (`taillan host valheim` and `taillan host valheim --port 2466`); pick one by its process ID (`--game <PID>`). Only one of them can use the game's kept invite (`--keep`), since a kept invite is one identity. For two kept codes, share the second by its ports with its own `--name` (`taillan host 2466-2467/udp --name "Valheim 2" --keep`), or give it its own `TAILLAN_HOME`.

## The app's window on a headless server

If you'd rather click than type, run the app with no window and reach it through SSH:

```sh
ssh -L 47800:127.0.0.1:47800 my-server
taillan ui --no-open --stay
```

Open the `http://127.0.0.1:47800/?t=...` link it prints in your own browser. You get the whole app (pick a game, see friends, lock, remove) for a server with no screen. `--stay` keeps it running after you close the browser. The port in the link must match on both ends of the tunnel; if 47800 was busy, use the one it printed.

The app only ever listens on `127.0.0.1` and needs the secret in that link, so an SSH tunnel is the way in. Don't expose it with a proxy.

## Scripts and automation

- **Invite in a file:** `--invite-file "$XDG_RUNTIME_DIR/taillan/invite.txt"` writes the code once it's ready and deletes it when sharing stops. Wait for the file to appear to know sharing has started.
- **Status as JSON:** `taillan status --json` lists every running session: game, invite, room lock, port groups and friends with their connection. A session still starting has `"starting": true` and `"session": null`.

  ```sh
  taillan status --json | jq -r '.[] | .session.friends[]? | select(.online) | .name'
  ```

- **Exit codes:** `taillan status` exits 0 while a game is shared (or joined and connected) and 1 otherwise; `--quiet` prints nothing. Good for health checks and monitoring.
- **No prompts:** with no terminal attached (a service, a container, a pipe), TailLAN never waits for input; a missing invite or game is an error instead.
- **Signals:** SIGTERM, SIGINT and SIGHUP stop sharing cleanly and tell friends. `taillan host` retries by itself while the network is down at start, so it's safe to start at boot.

## Security on a server

- **The invite code is the key.** Anyone with it can connect while you share. `taillan host` prints it, so it ends up in `journalctl`, `docker logs` and log collectors. If other people can read your logs, use `--print-invite=false` and get the code with `taillan invite` or `--invite-file` (readable only by TailLAN's user).
- **Kept invites** (`--keep`) are saved in `keys/` in the config folder. Treat that volume or folder, and its backups, as secret. `taillan retire <game>` retires one.
- **Only the game's ports are reachable**, and only on the address you chose with `--target`. Nothing else on the server or its network is exposed. The game's ports aren't opened on the server's network interfaces either: the only thing TailLAN listens on there is the tunnel's own UDP socket, which only accepts encrypted traffic from invite holders.
- **Managing sessions is local only.** Every running TailLAN serves its API on `127.0.0.1` behind a random secret kept in `run/`, which only TailLAN's user (and root) can read. In a sidecar setup the game server shares TailLAN's loopback, but not its `/data` volume, so it can't use the API.
- **Lock the room** once your regular group has joined; `kick` locks it for you.
- **Joining from a server** (`taillan join`) opens the game's ports on that server's `127.0.0.1` only, for programs on the same machine (a bot, a test). Ports a game marks for LAN play listen on all interfaces but still refuse other devices unless you pass `--allow-lan`.

## Troubleshooting

| Problem | What to do |
|---------|------------|
| `Couldn't reach a relay server` | The server has no internet yet, or blocks outbound traffic. TailLAN keeps retrying. It needs outbound HTTPS (TCP 443) to reach the relays, and outbound UDP for fast direct connections. `taillan doctor` checks both. |
| Status says `server NOT running` | The game server isn't listening on that port yet, or listens on another one: start it, or pass `--port`. In a container, check it's in the same network namespace (sidecar) or use `--target`. |
| Status says `can't tell if the server is running` | Normal with `--target` pointing elsewhere. If friends can't connect, the log says what happened (`nothing answered on port ...`). |
| The invite code changed after a restart | Use `--keep` (services and the container image do), and keep `TAILLAN_HOME` (`/data` in containers) on a persistent volume. The code also changes if the relay it used is retired; the log says so. |
| `couldn't reach your systemd user session` | `taillan service` talks to your own systemd session, which `su` and `sudo -u` don't start. Log in as that user directly (SSH), or write a [system unit](#by-hand). |
| A friend's TailLAN says the host *isn't sharing right now* | Your TailLAN isn't running, or is still starting: `taillan status` on the server. Their TailLAN connects by itself once it's up. |
| `permission denied` under `/data` | A bind mount not writable by user 65532: `chown 65532:65532` it, or run the container as your own user. |
| `TailLAN isn't running` from `taillan status` | Run it as the same user, with the same `TAILLAN_HOME`, as the session (`docker exec`, `sudo -u`). |
| Friends connect but are always *Relayed* | Both sides are behind strict NATs, or a firewall blocks UDP. It works, with more lag. `taillan doctor` shows the NAT type and whether UDP works. |
