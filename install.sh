#!/bin/sh
# Installs khmer-font on macOS and Linux.
set -eu

main() {
  from=${KHMER_FONT_DOWNLOADS:-https://github.com/MuyleangIng/khmer-font/releases/latest/download}
  case $(uname -s) in
    Darwin) os=darwin ;;
    Linux) os=linux ;;
    *) echo "On Windows, use install.ps1 in PowerShell." >&2; exit 1 ;;
  esac
  case $(uname -m) in
    arm64 | aarch64) arch=arm64 ;;
    x86_64 | amd64) arch=amd64 ;;
    *) echo "khmer-font has no version for $(uname -m)." >&2; exit 1 ;;
  esac
  file=khmer-font-$os-$arch
  temp=$(mktemp -d)
  trap 'rm -rf "$temp"' EXIT
  echo "Downloading khmer-font..."
  curl -fsSL "$from/$file" -o "$temp/khmer-font"
  curl -fsSL "$from/checksums.txt" -o "$temp/checksums.txt"
  want=$(awk -v f="$file" '$2 == f { print $1 }' "$temp/checksums.txt")
  if command -v sha256sum >/dev/null 2>&1; then
    got=$(sha256sum "$temp/khmer-font" | cut -d ' ' -f 1)
  else
    got=$(shasum -a 256 "$temp/khmer-font" | cut -d ' ' -f 1)
  fi
  if [ -z "$want" ] || [ "$want" != "$got" ]; then
    echo "The download is damaged. Nothing was installed." >&2
    exit 1
  fi
  chmod +x "$temp/khmer-font"
  if [ -t 1 ] && (: </dev/tty) 2>/dev/null; then
    "$temp/khmer-font" setup </dev/tty # the menu needs the keyboard, not this script
  else
    "$temp/khmer-font" setup --keep
  fi
}

main # last line, so a half downloaded script does nothing
