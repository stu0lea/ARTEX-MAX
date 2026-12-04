#!/usr/bin/env bash
# ARTEX 更新脚本：① Docker 更新（优先拉取镜像，失败则本地构建）  ② 本地编译更新（重建二进制）
# 与 install.sh 对应：install 负责首次落地，update 负责升级到新版本。
# DB 迁移无需手动执行——artex 每次启动都会幂等重跑 schema.sql（含 ADD COLUMN/CREATE
# INDEX IF NOT EXISTS），所以“重启即迁移”。数据（pgdata 卷、./data、./skills）不受影响。
set -euo pipefail
cd "$(cd "$(dirname "$0")" && pwd)"

info(){ printf '\033[36m[*]\033[0m %s\n' "$*"; }
ok(){   printf '\033[32m[+]\033[0m %s\n' "$*"; }
warn(){ printf '\033[33m[!]\033[0m %s\n' "$*"; }
die(){  printf '\033[31m[x]\033[0m %s\n' "$*" >&2; exit 1; }
ask(){  local p="$1" d="${2:-}" a; read -rp "$p${d:+ [$d]}: " a; echo "${a:-$d}"; }

host_arch(){
  case "$(uname -m)" in
    x86_64|amd64) echo amd64 ;;
    arm64|aarch64) echo arm64 ;;
    *) die "不支持的 CPU 架构：$(uname -m)（仅支持 amd64 / arm64）" ;;
  esac
}

ensure_build_tools(){
  command -v go >/dev/null 2>&1 || die "未检测到 Go（>=1.26）：https://go.dev/dl/"
  command -v npm >/dev/null 2>&1 || die "未检测到 npm：https://nodejs.org/"
  command -v rsync >/dev/null 2>&1 || die "未检测到 rsync，请先安装 rsync"
  ok "Go: $(go version)"
}

set_env_arch(){
  local arch="$1"
  if grep -q '^ARTEX_ARCH=' .env 2>/dev/null; then
    sed -i.bak "s|^ARTEX_ARCH=.*|ARTEX_ARCH=${arch}|" .env
    rm -f .env.bak
  else
    printf '\nARTEX_ARCH=%s\n' "$arch" >> .env
  fi
}

env_get(){
  [ -f .env ] || return 0
  sed -n "s/^$1=//p" .env | tail -1 | tr -d '\r'
}

# ── 可选：同步仓库到最新代码（compose/脚本/本地编译源码都靠它更新）───────
sync_repo(){
  [ -d .git ] && command -v git >/dev/null 2>&1 || { warn "非 git 工作副本，跳过 git pull"; return; }
  [ "$(ask '拉取最新代码 (git pull --ff-only)? (y/n)' y)" = y ] || return
  if ! git pull --ff-only; then
    warn "git pull 未能快进（本地有改动或分支分叉）——请手动处理后重试，本次沿用当前代码"
  fi
}

# ── ① Docker 更新 ───────────────────────────────
update_docker(){
  command -v docker >/dev/null 2>&1 && docker compose version >/dev/null 2>&1 \
    || die "未检测到 docker / docker compose，请先用 ./install.sh 安装部署"
  [ -f .env ] || die "未找到 .env，请先运行 ./install.sh 完成首次部署"

  local arch tag
  arch="$(host_arch)"
  set_env_arch "$arch"
  tag="$(env_get ARTEX_TAG)"

  ensure_build_tools
  info "编译 linux/${arch} 内嵌前端二进制…"
  ./build.sh --target "linux/${arch}"

  if [ -z "$tag" ] || [ "$tag" = local ]; then
    info "ARTEX_TAG=${tag:-local}：本地构建镜像并启动（artex 重启时自动迁移 schema）…"
    docker compose up -d --build artex
  elif docker compose pull artex; then
    ok "已拉取 artex-max:${tag}"
    docker compose up -d artex
  elif docker image inspect "artex-max:${tag}" >/dev/null 2>&1; then
    warn "拉取 artex-max:${tag} 失败，沿用本地已有镜像（如需重建镜像请手动 docker compose build artex）"
    docker compose up -d artex
  else
    warn "拉取 artex-max:${tag} 失败且本地无此镜像，改用本地构建"
    docker compose up -d --build artex
  fi
  ok "更新完成 → http://localhost:8787"
  info "查看日志：docker compose logs -f artex"
  info "清理旧镜像（可选）：docker image prune -f"
}

# ── ② 本地编译更新 ──────────────────────────────
update_local(){
  command -v go >/dev/null 2>&1 || die "未检测到 Go（>=1.26）：https://go.dev/dl/"
  [ -f config.json ] || warn "未找到 config.json——若首次部署请改用 ./install.sh"
  ok "Go: $(go version)"

  if command -v npm >/dev/null 2>&1; then
    info "重建前端静态产物…"
    ( cd web && npm ci && npm run build:static )
    rm -rf server/webui/dist && cp -r web/out server/webui/dist
    info "重新编译内嵌单二进制…"
    CGO_ENABLED=0 go build -tags embedui -trimpath -o artex ./cmd/artex
  else
    warn "未检测到 npm：编译**不内嵌前端**的后端（前端需另跑 npm run dev）"
    CGO_ENABLED=0 go build -o artex ./cmd/artex
  fi
  ok "编译完成 → ./artex"
  warn "请重启正在运行的 artex 进程以生效（重启时会自动迁移 schema）"
}

echo "=============================="
echo "  ARTEX 更新"
echo "  1) Docker 更新（优先拉取镜像，失败则本地构建）"
echo "  2) 本地更新（go 重新编译）"
echo "=============================="
case "$(ask '选择' 1)" in
  1) sync_repo; update_docker ;;
  2) sync_repo; update_local ;;
  *) die "无效选择" ;;
esac
