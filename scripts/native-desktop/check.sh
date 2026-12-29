#!/usr/bin/env bash
# 在一次性桌面和输入法配置中运行，避免按键落到开发者的桌面。
set -euo pipefail
cd "$(dirname "$0")/../.."
work=$(mktemp -d)
trap 'rm -r -- "$work"' EXIT
export GOWP_DESKTOP_FIXTURES="$work/pages"
go test -count=1 ./public/test/viewtest/templates -run '^TestAdminAccessMatrix$'
unset WAYLAND_DISPLAY SESSION_MANAGER DBUS_SESSION_BUS_ADDRESS
export XDG_SESSION_TYPE=x11 GTK_IM_MODULE=fcitx XMODIFIERS=@im=fcitx
export XDG_CONFIG_HOME="$work/config" XDG_CACHE_HOME="$work/cache" XDG_DATA_HOME="$work/data" XDG_RUNTIME_DIR="$work/run"
mkdir -m 700 -p "$XDG_RUNTIME_DIR" "$XDG_CACHE_HOME" "$XDG_DATA_HOME" "$XDG_CONFIG_HOME/fcitx5"
cat >"$XDG_CONFIG_HOME/fcitx5/profile" <<'CONF'
[Groups/0]
Name=Default
Default Layout=us
DefaultIM=pinyin

[Groups/0/Items/0]
Name=keyboard-us
Layout=

[Groups/0/Items/1]
Name=pinyin
Layout=

[GroupOrder]
0=Default
CONF
xvfb-run -a -s "-screen 0 1600x1050x24" /usr/bin/dbus-run-session -- bash -eu -c '
    export GOWP_TEST_DISPLAY="$DISPLAY"
    fcitx5 -D >"$XDG_RUNTIME_DIR/fcitx.log" 2>&1 &
    ime=$!
    # 等输入法写完临时词频文件再清理桌面，避免残留数据。
    finish() {
        kill "$ime" 2>/dev/null || true
        wait "$ime" || true
    }
    trap finish EXIT
    sleep 1
    kill -0 "$ime" || { cat "$XDG_RUNTIME_DIR/fcitx.log" >&2; exit 1; }
    node scripts/native-desktop/check.cjs
'
