#!/bin/sh
# Installs from dist/, changes the font, updates, and uninstalls. Changes the current home
# folder, so use a test machine or set HOME to an empty folder. Usage: tools/check-install.sh
set -eu
cd "$(dirname "$0")/.."
port=8479
python3 -m http.server $port --bind 127.0.0.1 --directory dist >/dev/null 2>&1 &
server=$!
trap 'kill $server' EXIT
sleep 1
export KHMER_FONT_DOWNLOADS=http://127.0.0.1:$port
case ${SHELL##*/} in zsh) rc=.zshrc ;; *) rc=.bashrc; [ "$(uname -s)" = Darwin ] && rc=.bash_profile ;; esac
touch "$HOME/$rc"
cp "$HOME/$rc" "$HOME/rc-before"

sh install.sh </dev/null | cat
kf=$HOME/.local/share/khmer-font/bin/khmer-font
"$kf" status
"$kf" font Battambang
"$kf" size large
"$kf" on
grep -q "khmer-font' start" "$HOME/$rc"
"$kf" update | grep newest
"$kf" status | grep 'Battambang'
if [ "$(uname -s)" = Linux ] && command -v fc-list >/dev/null; then fc-list | grep 'Khmer Cells'; fi
"$kf" uninstall --yes
cmp "$HOME/$rc" "$HOME/rc-before"
test ! -e "$HOME/.local/share/khmer-font"
echo "install check passed"
