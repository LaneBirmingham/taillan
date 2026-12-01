#!/bin/sh
# TailLAN installer for macOS and Linux: downloads the right file for
# this machine, checks it, and puts it on your PATH. No root needed.
#
#   curl -fsSL https://raw.githubusercontent.com/LaneBirmingham/taillan/main/install.sh | sh
#
# On a computer with a screen it then opens TailLAN, and adds it to your
# apps. On a server it prints what to run next. Anything after "sh -s --"
# is run as a taillan command once installed:
#
#   curl -fsSL .../install.sh | sh -s -- host valheim --keep
#   curl -fsSL .../install.sh | sh -s -- service install valheim
#
# Settings (environment variables):
#   TAILLAN_VERSION      a release to install, such as v0.2.0 (default: the latest)
#   TAILLAN_INSTALL_DIR  where to put it (default: ~/.local/bin)
#   TAILLAN_NO_OPEN=1    don't open TailLAN afterwards
#
# Windows: download taillan-windows-amd64.exe from the releases page
# and double-click it.
set -eu

repo="LaneBirmingham/taillan"
dir="${TAILLAN_INSTALL_DIR:-$HOME/.local/bin}"

say() { printf '%s\n' "$*"; }
fail() { printf 'TailLAN install: %s\n' "$*" >&2; exit 1; }
have() { command -v "$1" >/dev/null 2>&1; }

case "$(uname -s)" in
  Linux) os=linux ;;
  Darwin) os=darwin ;;
  *) fail "this installer is for macOS and Linux. On Windows, download taillan-windows-amd64.exe from https://github.com/$repo/releases/latest and double-click it." ;;
esac
case "$(uname -m)" in
  x86_64 | amd64) arch=amd64 ;;
  arm64 | aarch64) arch=arm64 ;;
  *) fail "there's no build for $(uname -m) processors; TailLAN needs a 64-bit x86 or ARM system." ;;
esac

file="taillan-$os-$arch"
if [ -n "${TAILLAN_VERSION:-}" ]; then
  base="https://github.com/$repo/releases/download/$TAILLAN_VERSION"
else
  base="https://github.com/$repo/releases/latest/download"
fi

if have curl; then
  fetch() { curl -fsSL --retry 2 -o "$2" "$1"; }
elif have wget; then
  fetch() { wget -q -O "$2" "$1"; }
else
  fail "curl or wget is needed to download TailLAN."
fi

mkdir -p "$dir"
tmp="$(mktemp -d "$dir/.taillan-install.XXXXXX")"
trap 'rm -rf "$tmp"' EXIT INT TERM

say "Downloading TailLAN ($os, $arch)..."
fetch "$base/$file" "$tmp/$file" || fail "couldn't download $base/$file. Check your internet connection${TAILLAN_VERSION:+, and that $TAILLAN_VERSION is a release}."
fetch "$base/SHA256SUMS" "$tmp/SHA256SUMS" || fail "couldn't download the checksums from $base."

# The release lists the SHA-256 of each file: make sure this is the one.
want="$(awk -v f="$file" '$2 == f || $2 == "*" f { print $1 }' "$tmp/SHA256SUMS")"
[ -n "$want" ] || fail "the release has no checksum for $file."
if have sha256sum; then
  got="$(sha256sum "$tmp/$file" | awk '{ print $1 }')"
elif have shasum; then
  got="$(shasum -a 256 "$tmp/$file" | awk '{ print $1 }')"
else
  fail "sha256sum or shasum is needed to check the download."
fi
[ "$got" = "$want" ] || fail "the download doesn't match its checksum (got $got, expected $want). Try again."

chmod 755 "$tmp/$file"
# Downloads made this way aren't quarantined by macOS, but a copy that
# was might be: clear it so the app opens without a warning.
if [ "$os" = darwin ] && have xattr; then
  xattr -d com.apple.quarantine "$tmp/$file" 2>/dev/null || true
fi
mv -f "$tmp/$file" "$dir/taillan"
bin="$dir/taillan"
rm -rf "$tmp"
trap - EXIT INT TERM
say "Installed $("$bin" version) to $bin"

# A screen means someone will want to click it: add TailLAN to the apps.
# All of this is optional, so nothing here stops the install.
desktop=
if [ "$os" = darwin ]; then
  desktop=mac
elif [ -n "${DISPLAY:-}${WAYLAND_DISPLAY:-}" ]; then
  desktop=linux
fi

app=
if [ "$desktop" = mac ]; then
  app="$HOME/Applications/TailLAN.app"
  if mkdir -p "$app/Contents/MacOS" 2>/dev/null; then
    cat >"$app/Contents/Info.plist" <<EOF
<?xml version="1.0" encoding="UTF-8"?>
<!DOCTYPE plist PUBLIC "-//Apple//DTD PLIST 1.0//EN" "http://www.apple.com/DTDs/PropertyList-1.0.dtd">
<plist version="1.0">
<dict>
  <key>CFBundleName</key><string>TailLAN</string>
  <key>CFBundleDisplayName</key><string>TailLAN</string>
  <key>CFBundleIdentifier</key><string>com.github.lanebirmingham.taillan</string>
  <key>CFBundleExecutable</key><string>TailLAN</string>
  <key>CFBundlePackageType</key><string>APPL</string>
  <key>CFBundleShortVersionString</key><string>1.0</string>
  <key>LSUIElement</key><true/>
</dict>
</plist>
EOF
    # The app is a pointer to the installed file, so updating that
    # updates the app.
    printf '#!/bin/sh\nexec "%s"\n' "$bin" >"$app/Contents/MacOS/TailLAN"
    chmod 755 "$app/Contents/MacOS/TailLAN"
    say "Added TailLAN to your Applications folder ($app)."
  else
    app=
  fi
elif [ "$desktop" = linux ]; then
  apps="${XDG_DATA_HOME:-$HOME/.local/share}/applications"
  if mkdir -p "$apps" 2>/dev/null; then
    cat >"$apps/taillan.desktop" <<EOF
[Desktop Entry]
Type=Application
Name=TailLAN
Comment=Play multiplayer games with friends, no port forwarding
Exec="$bin"
Icon=applications-games
Terminal=false
Categories=Game;
EOF
    say "Added TailLAN to your apps menu."
  fi
fi

case ":$PATH:" in
  *":$dir:"*) cmd=taillan ;;
  *)
    cmd="$bin"
    say ""
    say "To type just \"taillan\" from now on, add $dir to your PATH:"
    case "${SHELL:-}" in
      */zsh) say "  echo 'export PATH=\"$dir:\$PATH\"' >> ~/.zshrc && exec zsh" ;;
      */fish) say "  fish_add_path $dir" ;;
      *) say "  echo 'export PATH=\"$dir:\$PATH\"' >> ~/.profile && . ~/.profile" ;;
    esac
    ;;
esac

# Run the command that was asked for, with the terminal as its input
# (ours is the script when piped from curl).
if [ "$#" -gt 0 ]; then
  say ""
  if (: </dev/tty) 2>/dev/null; then
    exec "$bin" "$@" </dev/tty
  fi
  exec "$bin" "$@"
fi

say ""
if [ -n "$desktop" ] && [ -z "${TAILLAN_NO_OPEN:-}" ]; then
  say "Opening TailLAN. Got an invite? Copy it first and it's ready to join."
  say "Next time, open TailLAN from your apps, or run: $cmd"
  if [ -n "$app" ] && have open; then
    open "$app" && exit 0
  fi
  nohup "$bin" >/dev/null 2>&1 &
  exit 0
fi
say "Next:"
say "  $cmd                           open the app (join or host a game)"
say "  $cmd host <game> --keep        share a game server from this machine"
say "  $cmd service install <game>    ... and start it at every boot (Linux)"
say "  $cmd games                     list the games it knows"
say "Servers, Docker and Kubernetes: https://github.com/$repo/blob/main/docs/server.md"
