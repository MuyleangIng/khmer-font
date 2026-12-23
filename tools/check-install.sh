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
if [ "$(uname -s)" = Darwin ]; then # the background program repairs what is copied
  "$kf" copy --auto on
  piece=$(printf '\364\200\200\200') # U+100000, the first of khmer-font's characters
  printf %s "$piece" | LC_ALL=en_US.UTF-8 pbcopy
  sleep 3
  [ "$(LC_ALL=en_US.UTF-8 pbpaste)" = "$(printf %s "$piece" | "$kf" decode)" ]
  echo "automatic copy repaired the clipboard"
fi
"$kf" uninstall --yes
test ! -e "$HOME/Library/LaunchAgents/io.github.muyleanging.khmer-font.copy.plist"
cmp "$HOME/$rc" "$HOME/rc-before"
test ! -e "$HOME/.local/share/khmer-font"
echo "install check passed"
