#!/bin/sh
# SPDX-FileCopyrightText: Copyright The Cago Authors
# SPDX-License-Identifier: Apache-2.0

# cago-ui on Linux. The desktop UI (cago-ui-bin, beside this script) links
# GTK 4 and WebKitGTK 6.0; without them it fails before it starts, with only
# the dynamic loader's error. This launcher asks ldd first and, when a library
# is missing, says which and how to install it. When ldd cannot tell, it runs
# the UI anyway.
set -u

here=$(dirname -- "$(readlink -f -- "$0")")
bin=$here/cago-ui-bin

missing=
if out=$(LC_ALL=C ldd -- "$bin" 2>/dev/null); then
	missing=$(printf '%s\n' "$out" | awk '$2 == "=>" && $3 == "not" && $4 == "found" { print "  " $1 }')
fi
if [ -z "$missing" ]; then
	exec "$bin" "$@"
fi

# The language, as the command line picks it: CAGO_LANG, else the host's.
lang=en
for v in "${CAGO_LANG:-}" "${LC_ALL:-${LANG:-}}"; do
	case $v in
	zh*) lang=zh; break ;;
	en*) lang=en; break ;;
	esac
done

if [ "$lang" = zh ]; then
	cat >&2 <<EOF
cago-ui 需要 GTK 4 和 WebKitGTK 6.0（Debian 12、Ubuntu 24.04 及以上）。缺少这些库：
$missing
安装方法：
  Debian, Ubuntu：sudo apt install libgtk-4-1 libwebkitgtk-6.0-4
  Fedora：sudo dnf install gtk4 webkitgtk6.0
  Arch Linux：sudo pacman -S gtk4 webkitgtk-6.0
  openSUSE：sudo zypper install libgtk-4-1 libwebkitgtk-6_0-4
EOF
else
	cat >&2 <<EOF
cago-ui needs GTK 4 and WebKitGTK 6.0 (Debian 12, Ubuntu 24.04 or newer). These libraries are missing:
$missing
Install them:
  Debian, Ubuntu: sudo apt install libgtk-4-1 libwebkitgtk-6.0-4
  Fedora: sudo dnf install gtk4 webkitgtk6.0
  Arch Linux: sudo pacman -S gtk4 webkitgtk-6.0
  openSUSE: sudo zypper install libgtk-4-1 libwebkitgtk-6_0-4
EOF
fi
exit 1
