#!/bin/sh
# Optional read-only checks. Run as the same account that runs the panel.
set -eu
cd "$(dirname "$0")"
failed=0
bad() { printf '错误  %s\n' "$*" >&2; failed=1; }
ok() { printf '通过  %s\n' "$*"; }

# Match the panel's refusal of symlinks in any path component.
plain_path() {
    case "$1" in /*) ;; *) return 1 ;; esac
    component=$1
    while [ -n "$component" ] && [ "$component" != / ]; do
        if [ -L "$component" ]; then return 1; fi
        component=${component%/*}
    done
    return 0
}

case "$(uname -s)/$(uname -m)" in
    Linux/x86_64) ok "Linux x86_64" ;;
    *) bad "运行包需要 Linux x86_64" ;;
esac
if [ -x ./AbyssCore ]; then ok "AbyssCore 可执行"; else bad "请检查 chmod +x AbyssCore"; fi
if [ -c /dev/ptmx ] && [ -w /dev/ptmx ] && [ -d /dev/pts ]; then
    ok "伪终端设备可访问"
else
    bad "请检查 /dev/ptmx 权限和 /dev/pts 挂载"
fi
if [ -r /proc/self/stat ]; then ok "/proc 可访问"; else bad "请挂载 /proc"; fi
if [ "$(id -u)" = 0 ]; then printf '提示  建议使用独立的普通账户运行。\n'; fi
if [ -n "${XDG_DATA_HOME:-}" ]; then
    xdg="$XDG_DATA_HOME"
elif [ -n "${HOME:-}" ]; then
    xdg="$HOME/.local/share"
else
    xdg=""
fi
case "$xdg" in
    /*) plain_path "$xdg" || bad "数据目录含符号链接，请确认 XDG_DATA_HOME 的真实路径"
        printf '默认多人存档目录  %s/Daedalic Entertainment GmbH/Barotrauma/Multiplayer\n' "${xdg%/}" ;;
    *) bad "请设置绝对路径 HOME 或 XDG_DATA_HOME" ;;
esac
if [ "$#" -ge 1 ]; then
    case "$1" in
        /*) root="${1%/}" ;;
        *) bad "服务端目录必须是绝对路径"; exit 1 ;;
    esac
    if [ -f "$root/DedicatedServer" ] && [ -x "$root/DedicatedServer" ] && plain_path "$root/DedicatedServer"; then
        ok "DedicatedServer 可执行"
    else
        bad "请检查 DedicatedServer 名称、符号链接和可执行权限"
    fi
    if [ -w "$root" ]; then ok "服务端目录可写"; else bad "当前账户无法写入服务端目录"; fi
    for f in serversettings.xml config_player.xml; do
        if [ ! -r "$root/$f" ]; then printf '提示  根目录未找到可读的 %s，请先启动一次独立服或核对配置目录。\n' "$f"; fi
    done
fi
if [ "$#" -ge 2 ]; then
    case "$2" in
        /*/steamcmd.sh|/*/steamcmd)
            if [ -x "$2" ] && [ -f "$2" ] && plain_path "$2"; then ok "SteamCMD 可执行"; else bad "请检查 SteamCMD 路径、符号链接和权限"; fi ;;
        *) bad "请提供 steamcmd.sh 或 steamcmd 的绝对路径" ;;
    esac
fi
exit "$failed"
