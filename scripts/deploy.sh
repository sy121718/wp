#!/usr/bin/env bash
# deploy.sh — 将 build-release.sh 产出的单实例发行目录上传到指定主机并调用 server-deploy.sh。
#
# 本脚本不包含任何环境私有默认值（无硬编码主机、路径、私钥、配置压缩包或进程管理器），
# 所有部署目标参数必须由调用方显式提供，缺任一必填参数立即以退出码 2 拒绝。
#
# 必填环境变量：
#   RELEASE_DIR   本地发行目录（需包含 RELEASE_MANIFEST 与 SHA256SUMS，由 scripts/build-release.sh 生成）
#   DEPLOY_USER   SSH 登录用户
#   DEPLOY_HOST   目标主机地址或主机名
#   DEPLOY_ROOT   目标主机应用根目录（其下维护 releases/<id>、current 与持久目录）
#
# 可选环境变量：
#   DEPLOY_PORT            SSH 端口（默认 22）
#   RELEASE_ID             版本目录名（默认 <git_commit>-<YYYYMMDDHHMMSS>）
#   DEPLOY_CONFIG_PATH     远端配置文件路径（默认 <DEPLOY_ROOT>/config.yaml）
#   DEPLOY_RESTART_CMD     切版后在远端执行的重启/重载命令（未设置时仅完成切版，不擅自假设 nohup/systemd）
#   DEPLOY_SKIP_DOCTOR=1   显式跳过远端 wp doctor 预检
set -euo pipefail

usage() {
  sed -n '2,18p' "$0" | sed 's/^# \{0,1\}//' >&2
  exit 2
}

for var in RELEASE_DIR DEPLOY_USER DEPLOY_HOST DEPLOY_ROOT; do
  if [ -z "${!var:-}" ]; then
    echo "✗ 缺少必填环境变量：$var" >&2
    usage
  fi
done

DEPLOY_PORT="${DEPLOY_PORT:-22}"

for cmd in ssh rsync sha256sum; do
  if ! command -v "$cmd" >/dev/null 2>&1; then
    echo "✗ 缺少本地依赖：$cmd" >&2
    exit 1
  fi
done

[ -d "$RELEASE_DIR" ] || { echo "✗ 发行目录不存在：$RELEASE_DIR" >&2; exit 1; }
[ -f "$RELEASE_DIR/RELEASE_MANIFEST" ] || { echo "✗ 缺少 RELEASE_MANIFEST：$RELEASE_DIR" >&2; exit 1; }
[ -f "$RELEASE_DIR/SHA256SUMS" ] || { echo "✗ 缺少 SHA256SUMS：$RELEASE_DIR" >&2; exit 1; }

echo "› 校验本地发行包完整性 ..."
(cd "$RELEASE_DIR" && sha256sum --quiet -c SHA256SUMS) || { echo "✗ 本地发行包校验和不匹配" >&2; exit 1; }

if [ -z "${RELEASE_ID:-}" ]; then
  git_commit="$(sed -n 's/^git_commit=//p' "$RELEASE_DIR/RELEASE_MANIFEST" | head -1)"
  [ -n "$git_commit" ] || git_commit="release"
  RELEASE_ID="${git_commit}-$(date -u +%Y%m%d%H%M%S)"
fi

REMOTE_RELEASE_DIR="${DEPLOY_ROOT%/}/releases/${RELEASE_ID}"
SSH_TARGET="${DEPLOY_USER}@${DEPLOY_HOST}"
SSH_OPTS=(-p "$DEPLOY_PORT")
RSYNC_RSH="ssh -p ${DEPLOY_PORT}"

echo "› 确认远端版本目录未被占用：${REMOTE_RELEASE_DIR}"
ssh "${SSH_OPTS[@]}" "$SSH_TARGET" "test ! -e '$REMOTE_RELEASE_DIR' && mkdir -p '$REMOTE_RELEASE_DIR'" \
  || { echo "✗ 远端版本目录已存在或不可创建：$REMOTE_RELEASE_DIR" >&2; exit 1; }

echo "› 上传发行目录 → ${SSH_TARGET}:${REMOTE_RELEASE_DIR}/"
# 稀疏写入可减小程序缺页时一并映射的文件范围，效果取决于接收端 rsync、内核和文件系统。
rsync -az --sparse -e "$RSYNC_RSH" "${RELEASE_DIR%/}/" "${SSH_TARGET}:${REMOTE_RELEASE_DIR}/"

ROOT_DIR="$(cd "$(dirname "$0")/.." && pwd)"
REMOTE_INSTALLER="${DEPLOY_ROOT%/}/server-deploy.sh"
echo "› 上传 server-deploy.sh → ${SSH_TARGET}:${REMOTE_INSTALLER}"
rsync -az -e "$RSYNC_RSH" "${ROOT_DIR}/scripts/server-deploy.sh" "${SSH_TARGET}:${REMOTE_INSTALLER}"

REMOTE_ARGS=(--release-dir "$REMOTE_RELEASE_DIR" --app-root "$DEPLOY_ROOT")
[ -n "${DEPLOY_CONFIG_PATH:-}" ] && REMOTE_ARGS+=(--config "$DEPLOY_CONFIG_PATH")
[ -n "${DEPLOY_RESTART_CMD:-}" ] && REMOTE_ARGS+=(--restart-cmd "$DEPLOY_RESTART_CMD")
[ "${DEPLOY_SKIP_DOCTOR:-0}" = "1" ] && REMOTE_ARGS+=(--skip-doctor)

REMOTE_CMD="bash '$REMOTE_INSTALLER'"
for arg in "${REMOTE_ARGS[@]}"; do
  escaped="$(printf '%q' "$arg")"
  REMOTE_CMD="${REMOTE_CMD} ${escaped}"
done

echo "› 执行远端切版：$REMOTE_CMD"
ssh "${SSH_OPTS[@]}" "$SSH_TARGET" "$REMOTE_CMD"
