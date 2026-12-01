# TailLAN

**Play multiplayer games with friends over the internet, as if you were on the same LAN.** One person hosts and sends an invite; friends copy it, click Join and play. No accounts, no port forwarding, no router settings, no admin rights.

[![CI](https://github.com/LaneBirmingham/taillan/actions/workflows/ci.yml/badge.svg)](https://github.com/LaneBirmingham/taillan/actions/workflows/ci.yml)
[![Release](https://img.shields.io/github/v/release/LaneBirmingham/taillan)](https://github.com/LaneBirmingham/taillan/releases/latest)
[![License: MIT](https://img.shields.io/badge/license-MIT-blue)](LICENSE)

TailLAN is a single small app for Windows, macOS and Linux, built on [tailcat](https://github.com/tailscale/tailcat), Tailscale's open-source "netcat over WireGuard". Game traffic goes through an end-to-end encrypted tunnel straight to the host's computer.

## Join a friend's game

Your friend sends you an invite message. Then:

1. **Get TailLAN.** On Windows, download [taillan-windows-amd64.exe](https://github.com/LaneBirmingham/taillan/releases/latest/download/taillan-windows-amd64.exe). On a Mac or Linux, paste the line under [Download](#download) into a terminal.
2. **Copy the invite message** your friend sent.
3. **Open TailLAN and click Join game.** It finds the invite you copied. Then connect to the address it shows, in the game.

<table>
  <tr>
    <th width="50%">The invite is there when TailLAN opens: click <b>Join game</b></th>
    <th width="50%">In the game, connect to the address shown</th>
  </tr>
  <tr>
    <td><img src="docs/screenshots/join-1-paste.png" alt="Play screen with an invite filled in, showing who is hosting which game"></td>
    <td><img src="docs/screenshots/join-2-connected.png" alt="Connected screen: the address to type in Minecraft, with the world also listed under LAN worlds"></td>
  </tr>
</table>

There's nothing to set up: the invite carries the game, its ports and the steps. If your friend keeps the same invite code, TailLAN remembers the game, and next time it's one click under **Play again**.

## Host a game

<table>
  <tr>
    <th width="50%">1. Pick your game</th>
    <th width="50%">2. Start your game, then click <b>Start sharing</b></th>
  </tr>
  <tr>
    <td><img src="docs/screenshots/host-1-pick.png" alt="Play screen with the list of games to host"></td>
    <td><img src="docs/screenshots/host-2-start.png" alt="Minecraft host setup: steps to open the world to LAN, the port, and the Start sharing button"></td>
  </tr>
  <tr>
    <th colspan="2">3. Click <b>Copy invite message</b> and send it to your friends. They show up as they join.</th>
  </tr>
  <tr>
    <td colspan="2" align="center"><img src="docs/screenshots/host-3-sharing.png" width="75%" alt="Sharing screen: the invite code, the game server detected as running, and a friend connected directly"></td>
  </tr>
</table>

A game server that's already running on your computer is listed first, marked **Running on this computer**. The invite message tells friends where to get TailLAN and what to click, and stops working when you stop sharing (unless you tick **Keep the same invite code**).

Game not in the list? Pick **Another game** and type its ports, or [add it](docs/adding-a-game.md) for everyone.

## Download

**Windows:** download [taillan-windows-amd64.exe](https://github.com/LaneBirmingham/taillan/releases/latest/download/taillan-windows-amd64.exe) and double-click it. There's nothing to install. If Windows says it protected your PC, click **More info**, then **Run anyway**. If Windows Firewall asks, allow private networks.

**Mac or Linux:** open a terminal (on a Mac: press Cmd+Space, type `Terminal`, press Enter), paste this line and press Enter:

```sh
curl -fsSL https://raw.githubusercontent.com/LaneBirmingham/taillan/main/install.sh | sh
```

It downloads the right file for your computer, checks it, opens TailLAN and adds it to your apps. No password or admin rights are needed.

Prefer to pick the file yourself? Every build is on the [latest release](https://github.com/LaneBirmingham/taillan/releases/latest): `taillan-<system>-<processor>`, for Windows, macOS (`darwin`) and Linux on x86 (`amd64`) and ARM (`arm64`). On macOS and Linux, make it runnable first: `chmod +x taillan-* && ./taillan-*` (on a Mac, also `xattr -d com.apple.quarantine taillan-*`).

## Share a dedicated server

TailLAN runs fully from the command line, so it can share a game server on a VPS, NAS or Raspberry Pi. It needs no root and no open ports.

**On the server itself**, two commands:

```sh
curl -fsSL https://raw.githubusercontent.com/LaneBirmingham/taillan/main/install.sh | sh
taillan host valheim --keep        # prints the invite code; --keep keeps it the same every time
```

Run `taillan host` with no game and it offers the game servers it finds running. To share at every boot instead, with no terminal left open: `taillan service install valheim`.

**In Docker**, add TailLAN next to the game server in your Compose file:

```yaml
  taillan:
    image: ghcr.io/lanebirmingham/taillan:latest
    environment:
      TAILLAN_GAME: valheim
      TAILLAN_TARGET: valheim          # your game server's service name
    volumes: [taillan:/data]           # keeps the invite code the same
    restart: unless-stopped
```

Then `docker compose up -d` and `docker compose logs taillan` for the invite code. (Add `taillan:` under your file's `volumes:` too.)

- **Game server on another machine?** Add `--target <its IP>`.
- **Manage it from another shell:** `taillan status`, `taillan invite --message`, `taillan lock`, `taillan kick <name>`, `taillan stop`. Every flag can also be set as a `TAILLAN_*` environment variable.
- **Prefer clicking?** Run `ssh -L 47800:127.0.0.1:47800 my-server`, then `taillan ui --no-open --stay`, and open the link it prints in your own browser.

Sidecars, Kubernetes and everything else: [Running TailLAN on a server](docs/server.md).

## More

- [More about TailLAN](docs/README.md): features, the built-in games, finding a game's ports, the command line, security, limitations and how it works.
- [Running TailLAN on a server](docs/server.md): headless over SSH, a service that starts at boot, Docker sidecars, Kubernetes.
- [Add a game](docs/adding-a-game.md) (one JSON file, no code) or [write a game helper](docs/helpers.md).
- [Contributing](CONTRIBUTING.md) · [Security policy](SECURITY.md)

## License

[MIT](LICENSE). TailLAN is built on tailcat, Tailscale and other open source components under BSD 3-Clause and similar licenses. Their notices are in [THIRD_PARTY_NOTICES.txt](THIRD_PARTY_NOTICES.txt) and inside every binary (`taillan licenses`).

TailLAN is an independent project, not affiliated with or endorsed by Tailscale Inc. or any game publisher. Game names are trademarks of their owners.
