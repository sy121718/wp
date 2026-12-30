#!/usr/bin/env bash
# 离线验证发行目录和安装器的传输，所有写入都在临时目录内。
set -euo pipefail
cd "$(dirname "${BASH_SOURCE[0]}")/../.."
work="$(mktemp -d)"
trap 'rm -rf -- "$work"' EXIT
export RELEASE_DIR="$work/package" DEPLOY_ROOT="$work/target" RELEASE_ID=test
export DEPLOY_USER=demo DEPLOY_HOST=offline.invalid DEPLOY_PORT=22
unset DEPLOY_RESTART_CMD DEPLOY_CONFIG_PATH DEPLOY_SKIP_DOCTOR FAIL_UPLOAD
real_rsync="$(command -v rsync)"
export calls="$work/calls" real_rsync
mkdir -p "$RELEASE_DIR" "$DEPLOY_ROOT/releases" "$work/bin"
(
  cd "$RELEASE_DIR"
  printf 'git_commit=test\n' > RELEASE_MANIFEST
  { printf 'start'; head -c 524288 /dev/zero; printf 'end\0'; } > go_wp
  chmod 751 go_wp
  ln -s go_wp alias
  sha256sum RELEASE_MANIFEST go_wp > SHA256SUMS
)

cat > "$work/bin/ssh" <<'EOF'
#!/usr/bin/env bash
set -eu
case "${!#}" in
  "test ! -e "*) echo prepare >> "$calls" ;;
  "bash "*) echo activate >> "$calls" ;;
  *) exit 2 ;;
esac
EOF
cat > "$work/bin/rsync" <<'EOF'
#!/usr/bin/env bash
set -eu
src="${@: -2:1}"
dest="${!#}"
[[ "$dest" == "demo@offline.invalid:$DEPLOY_ROOT/"* ]]
if [[ "$src" == "$RELEASE_DIR/" ]]; then
  echo release >> "$calls"
  [[ " $* " == *" --sparse "* ]] || { echo "发行目录未启用稀疏传输" >&2; exit 1; }
  [[ "${FAIL_UPLOAD:-0}" == 0 ]] || exit 23
else
  echo installer >> "$calls"
  [[ " $* " != *" --sparse "* ]]
fi
exec "$real_rsync" "${@:1:$#-2}" "$src" "${dest#*:}"
EOF
chmod +x "$work/bin/"*
export PATH="$work/bin:$PATH"

bash scripts/deploy.sh
[[ "$(cat "$calls")" == $'prepare\nrelease\ninstaller\nactivate' ]]
received="$DEPLOY_ROOT/releases/$RELEASE_ID"
(cd "$received" && sha256sum -c SHA256SUMS)
[[ "$(stat -c %a "$received/go_wp")" == 751 && "$(readlink "$received/alias")" == go_wp ]]
cmp scripts/server-deploy.sh "$DEPLOY_ROOT/server-deploy.sh"

: > "$calls"
if FAIL_UPLOAD=1 bash scripts/deploy.sh; then
  echo "发行目录上传失败后仍返回成功" >&2
  exit 1
else
  [[ $? == 23 ]]
fi
[[ "$(cat "$calls")" == $'prepare\nrelease' ]]
: > "$calls"
echo bad >> "$RELEASE_DIR/go_wp"
if bash scripts/deploy.sh; then
  echo "校验失败后仍返回成功" >&2
  exit 1
fi
[[ ! -s "$calls" ]]
echo "✓ 发行目录、安装器和失败中断验证通过"
