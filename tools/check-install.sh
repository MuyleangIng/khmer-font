#!/bin/sh
# Installs from dist/, changes the font, updates, and uninstalls. Changes the current home
# folder, so use a test machine or set HOME to an empty folder. Usage: tools/check-install.sh
set -eu
cd "$(dirname "$0")/.."
port=8479
python3 -m http.server $port --bind 127.0.0.1 --directory dist >/dev/null 2>&1 &
server=$!
trap 'kill $server' EXIT
export KHMER_FONT_DOWNLOADS=http://127.0.0.1:$port
tries=0
until curl -fs "$KHMER_FONT_DOWNLOADS/checksums.txt" >/dev/null; do # slow computers need a moment
  tries=$((tries + 1))
  [ $tries -lt 60 ] || { echo "the test server did not start"; exit 1; }
  sleep 1
done
case ${SHELL##*/} in zsh) rc=.zshrc ;; *) rc=.bashrc; [ "$(uname -s)" = Darwin ] && rc=.bash_profile ;; esac
touch "$HOME/$rc"
cp "$HOME/$rc" "$HOME/rc-before"

sh install.sh </dev/null >"$HOME/install-log" 2>&1 || { cat "$HOME/install-log"; exit 1; }
cat "$HOME/install-log"
kf=$HOME/.local/share/khmer-font/bin/khmer-font
"$kf" status
"$kf" font Battambang
"$kf" size large
"$kf" on
grep -q "khmer-font' start" "$HOME/$rc"
"$kf" update | grep newest
"$kf" status | grep 'Battambang'
if [ "$(uname -s)" = Linux ] && command -v fc-list >/dev/null; then fc-list | grep 'Khmer Cells'; fi
if [ "$(uname -s)" = Darwin ] && [ -n "${CI:-}" ]; then # changes the clipboard: only on test machines
  "$kf" copy --auto on
  "$kf" status | grep '^auto copy: on$'
  export LC_ALL=en_US.UTF-8
  piece=$(printf '\364\200\200\200') # U+100000, the first of khmer-font's characters
  sleep 2
  printf %s "$piece" | pbcopy
  sleep 3
  [ "$(pbpaste)" = "$piece" ] # not from a terminal: another app's symbol
  app=$(mktemp -d)/Stand-in.app # looks like kitty to the system
  osacompile -o "$app" -e 'display dialog "khmer-font test" giving up after 60'
  plutil -replace CFBundleIdentifier -string net.kovidgoyal.kitty "$app/Contents/Info.plist"
  codesign --force -s - "$app" 2>/dev/null
  pkill -x UserNotificationCenter || true # a question about this script's own web server, it stays in front
  open "$app"
  tries=0
  until lsappinfo info -only bundleid "$(lsappinfo front)" | grep -q kitty; do
    tries=$((tries + 1))
    [ $tries -lt 30 ] || { echo "the test app did not come to the front"; lsappinfo info "$(lsappinfo front)"; lsappinfo list | grep -i -A4 stand-in; exit 1; }
    sleep 1
  done
  printf x | pbcopy
  sleep 2
  printf %s "$piece" | pbcopy
  sleep 3
  [ "$(pbpaste)" = "$(printf %s "$piece" | "$kf" decode)" ]
  echo "automatic copy repaired what a terminal copied, and nothing else"
fi
"$kf" uninstall --yes
test ! -e "$HOME/Library/LaunchAgents/io.github.muyleanging.khmer-font.copy.plist"
cmp "$HOME/$rc" "$HOME/rc-before"
test ! -e "$HOME/.local/share/khmer-font"
echo "install check passed"
