#!/bin/bash
# Takes the README's screenshots into build/screenshots (see SKILL.md).
set -euo pipefail
cd "$(dirname "$0")/../../.."
root=$PWD
out="$root/build/screenshots"

if ! command -v mygo-automation >/dev/null; then
	echo "mygo-automation is missing. Install the version in go.mod:" >&2
	echo "  go install github.com/egoist/mygo/cmd/mygo-automation@$(go list -m -f '{{.Version}}' github.com/egoist/mygo)" >&2
	exit 1
fi

name=RelayShots # not Relay, whose settings are the user's
tmp=$(cd "$(mktemp -d -t relay)" && pwd -P)
home="$tmp/home"
app="$tmp/$name.app"
sock="$tmp/a.sock"
export MYGO_AUTOMATION_SESSION=relay-shots

# tree prints the process $1 and all it started.
tree() {
	local child
	for child in $(pgrep -P "$1" || true); do tree "$child"; done
	echo "$1"
}

# quit ends the copy of Relay with its shells, Vim and stand-ins.
quit() {
	local app_pid pids
	app_pid=$(pgrep -f "^$app/" || true)
	rm -f "$sock"
	[ -n "$app_pid" ] || return 0
	pids=$(tree "$app_pid")
	kill $pids 2>/dev/null || true
	sleep 0.5
	kill -9 $pids 2>/dev/null || true # shells ignore the first
	sleep 0.3
}
trap 'quit; rm -rf "$tmp"' EXIT

mkdir -p "$out"
# A bundle, for macOS to give its window the focus.
mkdir -p "$app/Contents/MacOS" "$app/Contents/Resources"
go build -tags e2e -o "$app/Contents/MacOS/$name" .
cat >"$app/Contents/Info.plist" <<PLIST
<?xml version="1.0" encoding="UTF-8"?>
<!DOCTYPE plist PUBLIC "-//Apple//DTD PLIST 1.0//EN" "http://www.apple.com/DTDs/PropertyList-1.0.dtd">
<plist version="1.0"><dict>
<key>CFBundleExecutable</key><string>$name</string>
<key>CFBundleIdentifier</key><string>io.github.a-lohinov.relay.shots</string>
<key>CFBundleName</key><string>$name</string>
<key>CFBundlePackageType</key><string>APPL</string>
<key>NSHighResolutionCapable</key><true/>
</dict></plist>
PLIST

# A home folder with a project, and stand-ins for Claude Code and Codex, whose
# scripts stay running for Relay to know them by their names.
project="$home/dev/daily-gift"
mkdir -p "$project" "$home/.local/bin" "$home/.codex/sessions"
# Ghostty's library, which a bundle carries rather than downloads.
lib=$(find "$HOME/Library/Caches/mygo/natives" build -name libghostty-vt.dylib 2>/dev/null | head -1 || true)
if [ -z "$lib" ]; then
	echo "libghostty-vt.dylib is missing. Run scripts/test-build.sh first." >&2
	exit 1
fi
cp "$lib" "$app/Contents/Resources/"
cat >"$home/.zshrc" <<RC
export PATH="\$HOME/.local/bin:$(dirname "$(command -v go)"):/usr/bin:/bin"
export GOCACHE="$(go env GOCACHE)" GOFLAGS=-count=1 GOTOOLCHAIN=local LESS=FRX
unset HISTFILE
PS1="%F{green}➜%f %1~ "
RC
cat >"$home/.gitconfig" <<'RC'
[user]
	name = Maya
	email = maya@example.com
[init]
	defaultBranch = main
[advice]
	detachedHead = false
RC
cat >"$home/.local/bin/claude" <<'SH'
#!/bin/sh
printf '\033]7501;state=working:app=claude\007\n  Reading gift.go\n  Updating 2 files\n'
sleep 600
SH
cat >"$home/.local/bin/codex" <<'SH'
#!/bin/sh
printf '\033]7501;state=blocked:app=codex:kind=permission\007\n  Run go test?\n'
sleep 600
SH
chmod +x "$home/.local/bin/"*
cat >"$project/go.mod" <<'GO'
module gift

go 1.24
GO
cat >"$project/gift.go" <<'GO'
package gift

import "time"

const day = 24 * time.Hour

// Gift rewards a daily visit.
type Gift struct {
	Day   int
	Coins int
}

// Next is the gift for a streak.
func Next(streak int) Gift {
	n := streak%7 + 1
	return Gift{n, n * 50}
}

// Ready is true a day later.
func Ready(last, now time.Time) bool {
	return now.Sub(last) >= day
}
GO
cat >"$project/gift_test.go" <<'GO'
package gift

import (
	"testing"
	"time"
)

func TestNext(t *testing.T) {
	if g := Next(7); g.Day != 1 || g.Coins != 50 {
		t.Error(g)
	}
}

func TestReady(t *testing.T) {
	if now := time.Now(); !Ready(now.Add(-day), now) {
		t.Error("not ready")
	}
}
GO
(
	export HOME="$home" GIT_CONFIG_NOSYSTEM=1
	cd "$project"
	git init -q
	git add go.mod && git commit -qm "Start the daily gift"
	git add gift.go && git commit -qm "Give more for streaks"
	git add gift_test.go && git commit -qm "Test the timer"
	git worktree add -q -b feature/login ../gift-login HEAD~1
)

# prepare writes what Relay starts with, in the appearance $1.
prepare() {
	/usr/bin/python3 -I - "$1" "$home" "$name" "$root/tools.go" <<'PY'
import json, os, re, sys, time
mode, home, name, tools = sys.argv[1:]
data = f"{home}/Library/Application Support/{name}"
os.makedirs(data, exist_ok=True)
project, now = f"{home}/dev/daily-gift", int(time.time())
hidden = [t for t in re.findall(r'\{name: "([^"]+)"', open(tools).read()) if t not in ("Claude Code", "Codex")]
tab = lambda path, **more: {"panes": {"dir": path}, **more}
def write(path, value):
    with open(path, "w") as f:
        json.dump(value, f)
        f.write("\n")
write(f"{data}/preferences.json", {
    "settings": {"Appearance": mode, "InterfaceStyle": "classic", "AutoUpdate": False, "KeepRunning": False,
        "AgentNotifications": False, "CommandNotifications": False, "DockBadge": False, "MenuBarAgents": False,
        "ClaudeLimits": True, "HiddenTools": "\n".join(hidden)},
    "projects": [{"path": project, "name": "daily-gift", "color": "Orange"}],
    "session": [{"groups": [
        {"name": "quiet-harbor", "tabs": [tab(home)]},
        {"name": "daily-gift", "path": project, "tabs": [tab(project), tab(project), tab(project, shown=True)]},
    ]}],
})
write(f"{data}/window-state.json", {"main": {"x": 160, "y": 120, "width": 1000, "height": 620}})
write(f"{data}/claude-limits.json", {
    "five_hour": {"used_percentage": 38, "resets_at": now + 9000},
    "seven_day": {"used_percentage": 21, "resets_at": now + 300000},
})
write(f"{home}/.codex/sessions/one.jsonl", {
    "timestamp": time.strftime("%Y-%m-%dT%H:%M:%SZ", time.gmtime(now)),
    "payload": {"type": "token_count", "rate_limits": {"primary": {"used_percent": 62, "window_minutes": 300, "resets_at": now + 7000}}},
})
PY
	printf 'syntax on\nset number background=%s laststatus=0 noruler noshowcmd noshowmode shortmess+=F tabstop=4 viminfo= noswapfile\n' "$1" >"$home/.vimrc"
}

a() { mygo-automation "$@" >/dev/null; }

# ref prints the ref of the first element whose line has $1.
ref() {
	local found
	for _ in $(seq 20); do
		found=$(mygo-automation snapshot | grep -F -- "$1" | grep -oE '@e[0-9]+' | head -1 || true)
		if [ -n "$found" ]; then
			echo "$found"
			return
		fi
		sleep 0.2
	done
	echo "Found no element with: $1" >&2
	return 1
}

press() {
	local r
	r=$(ref "$1")
	a press "$r"
	sleep 0.5
}

enter() {
	a type "$1"
	a key Enter
	sleep "${2:-0.6}"
}

command_named() {
	press '[button] "Command Palette"'
	local r
	r=$(ref '[comboBox] "Search"')
	a fill "$r" "$1"
	sleep 0.3
	a key Enter
	sleep 0.9
}

shot() {
	a pointer move 420 600 # off the controls
	# A window in the background has dimmer text.
	for _ in $(seq 25); do
		mygo-automation windows | grep -q focused && break
		sleep 0.2
	done
	mygo-automation windows | grep -q focused || echo "$1 was taken in the background: take it again" >&2
	sleep 0.6
	a screenshot "$out/$1.png"
	echo "$out/$1.png"
}

for mode in light dark; do
	prepare "$mode"
	open -n -F --env HOME="$home" --env USER=maya --env LOGNAME=maya --env SHELL=/bin/zsh \
		--env MYGO_AUTOMATION="$sock" "$app"
	for _ in $(seq 60); do
		[ -S "$sock" ] && break
		sleep 0.2
	done
	a open --socket "$sock"
	sleep 1.5

	# Each command changes the name of its tab, so the next is the first zsh.
	press '[treeItem] "zsh, daily-gift'
	enter claude 1
	press '[treeItem] "zsh, daily-gift'
	enter codex 1
	press '[treeItem] "zsh, daily-gift'
	sleep 3
	enter "git status"
	enter "git worktree list | sed 's|.*/dev|~/dev|'"
	shot "window-$mode"

	press '[button] "Command Palette"'
	shot "palette-$mode"
	a key Escape
	sleep 0.4

	enter clear 0.2
	enter "vim gift.go" 1
	command_named "Split Right"
	enter "go test -v" 4
	command_named "Split Down"
	enter "git log --oneline" 0.8
	a click 420 300 # Vim's pane
	shot "panes-$mode"
	a close
	quit
done

for f in "$out"/*.png; do
	size=$(sips -g pixelWidth -g pixelHeight "$f" | awk '/pixel/{printf "%s ", $2}')
	[ "$size" = "2000 1240 " ] || echo "Unexpected size of ${f##*/}: $size" >&2
done
