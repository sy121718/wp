#!/usr/bin/env bash
# server-deploy.sh — 在单实例宿主机（或隔离演练目录）安装/切换 build-release.sh 产出的发行目录。
#
# 安全约定：
#   - 不包含任何硬编码生产路径、配置压缩包或进程杀停逻辑（无 kill -9 / nohup 默认行为）；
#   - 切版前校验 RELEASE_MANIFEST 与 SHA256SUMS；
#   - 保留 app_root 下的持久目录与配置（config.yaml、public/logs、public/storage、public/runtime）；
#   - 切版前执行 wp doctor（除非显式 --skip-doctor），失败则不动 current 软链；
#   - 重启失败且指定 --rollback-on-restart-fail 时，仅当新旧版本 schema_digest 一致才允许自动回退软链，
#     防止在数据库水位变更后盲目回退旧二进制。
#
# 用法：
#   bash scripts/server-deploy.sh --release-dir <DIR> --app-root <DIR> \
#     [--config <FILE>] [--restart-cmd <CMD>] [--rollback-on-restart-fail] [--skip-doctor]
set -euo pipefail

usage() {
  sed -n '2,14p' "$0" | sed 's/^# \{0,1\}//' >&2
  exit 2
}

RELEASE_DIR=""
APP_ROOT=""
CONFIG_PATH=""
RESTART_CMD=""
ROLLBACK_ON_FAIL=0
SKIP_DOCTOR=0

while [ "$#" -gt 0 ]; do
  case "$1" in
    --release-dir) RELEASE_DIR="${2:-}"; shift 2 ;;
    --app-root) APP_ROOT="${2:-}"; shift 2 ;;
    --config) CONFIG_PATH="${2:-}"; shift 2 ;;
    --restart-cmd) RESTART_CMD="${2:-}"; shift 2 ;;
    --rollback-on-restart-fail) ROLLBACK_ON_FAIL=1; shift ;;
    --skip-doctor) SKIP_DOCTOR=1; shift ;;
    -h|--help) usage ;;
    *) echo "✗ 未知参数：$1" >&2; usage ;;
  esac
done

if [ -z "$RELEASE_DIR" ] || [ -z "$APP_ROOT" ]; then
  echo "✗ 必须显式提供 --release-dir 与 --app-root" >&2
  usage
fi

[ -d "$RELEASE_DIR" ] || { echo "✗ 发行目录不存在：$RELEASE_DIR" >&2; exit 1; }
[ -f "$RELEASE_DIR/RELEASE_MANIFEST" ] || { echo "✗ 缺少 RELEASE_MANIFEST：$RELEASE_DIR" >&2; exit 1; }
[ -f "$RELEASE_DIR/SHA256SUMS" ] || { echo "✗ 缺少 SHA256SUMS：$RELEASE_DIR" >&2; exit 1; }
[ -x "$RELEASE_DIR/go_wp" ] || { echo "✗ 缺少可执行文件：$RELEASE_DIR/go_wp" >&2; exit 1; }
[ -x "$RELEASE_DIR/wp" ] || { echo "✗ 缺少可执行文件：$RELEASE_DIR/wp" >&2; exit 1; }

RELEASE_DIR="$(cd "$RELEASE_DIR" && pwd)"
mkdir -p "$APP_ROOT"
APP_ROOT="$(cd "$APP_ROOT" && pwd)"
[ -n "$CONFIG_PATH" ] || CONFIG_PATH="$APP_ROOT/config.yaml"

echo "› [1/4] 校验发行包完整性：$RELEASE_DIR"
(cd "$RELEASE_DIR" && sha256sum --quiet -c SHA256SUMS) || { echo "✗ 校验和不匹配，中止切版" >&2; exit 1; }

# 关联持久配置与目录（存在则以软链挂载进版本目录，绝不覆盖宿主机原文件）。
echo "› [2/4] 准备持久目录与配置挂载（不覆盖既有文件）"
mkdir -p "$APP_ROOT/public/logs" "$APP_ROOT/public/storage" "$APP_ROOT/public/runtime" "$RELEASE_DIR/public"
if [ -f "$CONFIG_PATH" ] && [ ! -e "$RELEASE_DIR/config.yaml" ]; then
  ln -s "$CONFIG_PATH" "$RELEASE_DIR/config.yaml"
fi
for rel in logs storage runtime; do
  if [ ! -e "$RELEASE_DIR/public/$rel" ]; then
    ln -s "$APP_ROOT/public/$rel" "$RELEASE_DIR/public/$rel"
  fi
done

if [ "$SKIP_DOCTOR" -ne 1 ]; then
  echo "› [3/4] 执行发行目录环境预检：wp doctor -config $CONFIG_PATH"
  if ! (cd "$RELEASE_DIR" && ./wp doctor -config "$CONFIG_PATH"); then
    echo "✗ wp doctor 预检失败，保持原有 current 软链不变" >&2
    exit 1
  fi
else
  echo "› [3/4] 已显式指定 --skip-doctor，跳过 wp doctor 预检"
fi

CURRENT_LINK="$APP_ROOT/current"
PREV_TARGET=""
if [ -L "$CURRENT_LINK" ]; then
  PREV_TARGET="$(readlink -f "$CURRENT_LINK" 2>/dev/null || readlink "$CURRENT_LINK")"
fi

schema_digest_of() {
  local dir="$1"
  [ -f "$dir/RELEASE_MANIFEST" ] || return 0
  sed -n 's/^schema_digest=//p' "$dir/RELEASE_MANIFEST" | head -1 | awk '{print $1}'
}

TMP_LINK="$APP_ROOT/.current.tmp.$$"
ln -sfn "$RELEASE_DIR" "$TMP_LINK"
mv -Tf "$TMP_LINK" "$CURRENT_LINK"
echo "› [4/4] 已原子切换 current → $RELEASE_DIR"

if [ -n "$RESTART_CMD" ]; then
  echo "› 执行重启命令：$RESTART_CMD"
  if ! bash -c "$RESTART_CMD"; then
    echo "✗ 重启命令失败" >&2
    if [ "$ROLLBACK_ON_FAIL" -eq 1 ] && [ -n "$PREV_TARGET" ] && [ -d "$PREV_TARGET" ]; then
      new_digest="$(schema_digest_of "$RELEASE_DIR")"
      prev_digest="$(schema_digest_of "$PREV_TARGET")"
      if [ -n "$new_digest" ] && [ "$new_digest" = "$prev_digest" ]; then
        ln -sfn "$PREV_TARGET" "$TMP_LINK"
        mv -Tf "$TMP_LINK" "$CURRENT_LINK"
        echo "  ⚠ schema_digest 一致（$new_digest），已自动回退 current → $PREV_TARGET" >&2
      else
        echo "  ✗ schema_digest 不一致（prev=${prev_digest:-unknown} new=${new_digest:-unknown}），拒绝盲目回退旧二进制，请人工核对数据库水位！" >&2
      fi
    fi
    exit 1
  fi
else
  echo "› 未提供 --restart-cmd，已完成软链切换（请由运维侧进程管理器重载服务）"
fi
