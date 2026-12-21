#!/usr/bin/env bash
# Modo desenvolvimento: executa backend Go (:8787) + proxy de tráfego (:8788)
# junto com o frontend Next.js (:3000) com hot-reload.
# O frontend faz proxy de /api para o backend; pressione Ctrl-C para encerrar tudo.
#
# Para compilação em binário único (frontend embutido), use ./build.sh && ./start.sh.
set -euo pipefail
cd "$(dirname "$0")"

# shellcheck source=scripts/deploy-lib.sh
. ./scripts/deploy-lib.sh

# Encerra todos os processos filhos do grupo (backend + frontend) ao sair.
cleanup() { kill 0 2>/dev/null || true; }
trap cleanup EXIT INT TERM

# Backend Go (sem frontend embutido)
go run ./cmd/artex -addr :8787 -proxy 127.0.0.1:8788 &

# Frontend Next.js em modo dev (/api redirecionado para :8787)
( cd web && npm run dev ) &

echo "$(msg \
  '[dev] 后端 :8787 / 代理 :8788 / 前端 http://localhost:3000  (Ctrl-C 退出)' \
  '[dev] Backend :8787 / Proxy :8788 / Frontend http://localhost:3000  (Ctrl-C to exit)' \
  '[dev] Backend :8787 / Proxy :8788 / Frontend http://localhost:3000  (Ctrl-C para sair)')"
wait
