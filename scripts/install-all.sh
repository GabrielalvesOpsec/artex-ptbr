#!/usr/bin/env bash
# =============================================================================
# ARTEX (fork pt-BR) - Instalação completa em bare metal
# =============================================================================
# Execute como root a partir de qualquer diretório:
#   sudo bash scripts/install-all.sh
#
# Variáveis opcionais:
#   ARTEX_PG_USER=artex           Role dedicada PostgreSQL (padrão: artex; nunca postgres)
#   ARTEX_PG_DB=artex             Nome do banco PostgreSQL (padrão: artex)
#   ARTEX_PG_PASSWORD=...         Senha da role dedicada (padrão: gerada com openssl rand)
#   ARTEX_OVERWRITE_ENV=1         Regenera .env existente após criar backup .env.bak.<ts>
#   ARTEX_SKIP_NGINX=1            Pula a instalação/configuração do Nginx
#   ARTEX_SKIP_UFW=1              Pula a configuração do UFW
#   ARTEX_REBUILD=1               Recompila ./artex mesmo se já existir
# =============================================================================
set -euo pipefail

if [ "$(id -u)" -ne 0 ]; then
  echo "ERRO: execute este script como root (ex.: sudo bash scripts/install-all.sh)." >&2
  exit 1
fi

ARTEX_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
cd "$ARTEX_DIR"

RUN_USER="${SUDO_USER:-}"
if [ -n "$RUN_USER" ] && ! id "$RUN_USER" >/dev/null 2>&1; then
  RUN_USER=""
fi

PG_APP_USER="${ARTEX_PG_USER:-artex}"
PG_DB_NAME="${ARTEX_PG_DB:-artex}"

if ! printf '%s' "$PG_APP_USER" | grep -Eq '^[a-zA-Z_][a-zA-Z0-9_]*$'; then
  echo "ERRO: ARTEX_PG_USER inválido: ${PG_APP_USER}" >&2
  exit 1
fi
if [ "$PG_APP_USER" = "postgres" ]; then
  echo "ERRO: por segurança, use uma role dedicada (não 'postgres') em ARTEX_PG_USER." >&2
  exit 1
fi
if ! printf '%s' "$PG_DB_NAME" | grep -Eq '^[a-zA-Z_][a-zA-Z0-9_]*$'; then
  echo "ERRO: ARTEX_PG_DB inválido: ${PG_DB_NAME}" >&2
  exit 1
fi

echo "================================================================="
echo "  ARTEX pt-BR - Instalação completa em bare metal"
echo "  Diretório: ${ARTEX_DIR}"
echo "================================================================="
echo ""

# --- 1. Verificar dependências ---
echo "[1/6] Verificando dependências..."
command -v go >/dev/null 2>&1      || { echo "ERRO: Go não encontrado (necessário Go >= 1.26)." >&2; exit 1; }
command -v node >/dev/null 2>&1    || { echo "ERRO: Node.js não encontrado." >&2; exit 1; }
command -v npm >/dev/null 2>&1     || { echo "ERRO: npm não encontrado." >&2; exit 1; }
command -v psql >/dev/null 2>&1    || { echo "ERRO: PostgreSQL client (psql) não encontrado." >&2; exit 1; }
command -v openssl >/dev/null 2>&1 || { echo "ERRO: openssl não encontrado." >&2; exit 1; }

echo "  Go:      $(go version)"
echo "  Node.js: $(node --version)"
echo "  Nginx:   $(nginx -v 2>&1 || echo 'será instalado')"

# --- 2. Banco de dados PostgreSQL (role dedicada sem privilégios de superusuário) ---
echo ""
echo "[2/6] Configurando PostgreSQL (role dedicada '${PG_APP_USER}', banco '${PG_DB_NAME}')..."
if ! sudo -u postgres psql -c "SELECT 1" >/dev/null 2>&1; then
  echo "ERRO: não foi possível conectar ao PostgreSQL como usuário 'postgres'." >&2
  echo "      Verifique se o serviço está ativo (ex.: sudo systemctl start postgresql)." >&2
  exit 1
fi

ENV_FILE="$ARTEX_DIR/.env"
ENV_EXISTED=0
WRITE_NEW_ENV=1
if [ -f "$ENV_FILE" ]; then
  ENV_EXISTED=1
  if [ "${ARTEX_OVERWRITE_ENV:-0}" != "1" ]; then
    WRITE_NEW_ENV=0
  fi
fi

ROLE_EXISTS="$(sudo -u postgres psql -Atq -v app_user="$PG_APP_USER" \
  -c "SELECT 1 FROM pg_roles WHERE rolname = :'app_user';" 2>/dev/null || true)"

PG_PASSWORD="${ARTEX_PG_PASSWORD:-}"
NEED_PASSWORD_SYNC=0
if [ "$ROLE_EXISTS" != "1" ]; then
  if [ -z "$PG_PASSWORD" ]; then
    PG_PASSWORD="$(openssl rand -hex 24)"
  fi
  NEED_PASSWORD_SYNC=1
elif [ -n "$PG_PASSWORD" ]; then
  NEED_PASSWORD_SYNC=1
elif [ "$WRITE_NEW_ENV" -eq 1 ]; then
  PG_PASSWORD="$(openssl rand -hex 24)"
  NEED_PASSWORD_SYNC=1
fi

if [ "$ROLE_EXISTS" != "1" ]; then
  escaped_pw="${PG_PASSWORD//\'/\'\'}"
  sudo -u postgres psql -v ON_ERROR_STOP=1 -q <<SQL
SET standard_conforming_strings = on;
CREATE ROLE "${PG_APP_USER}" LOGIN NOSUPERUSER NOCREATEDB NOCREATEROLE NOREPLICATION PASSWORD '${escaped_pw}';
SQL
  echo "  Role '${PG_APP_USER}' criada (sem privilégios de superusuário)."
elif [ "$NEED_PASSWORD_SYNC" -eq 1 ]; then
  escaped_pw="${PG_PASSWORD//\'/\'\'}"
  sudo -u postgres psql -v ON_ERROR_STOP=1 -q <<SQL
SET standard_conforming_strings = on;
ALTER ROLE "${PG_APP_USER}" LOGIN NOSUPERUSER NOCREATEDB NOCREATEROLE NOREPLICATION PASSWORD '${escaped_pw}';
SQL
  echo "  Senha da role dedicada '${PG_APP_USER}' sincronizada."
else
  echo "  Role '${PG_APP_USER}' já existe (senha preservada)."
fi

DB_EXISTS="$(sudo -u postgres psql -Atq -v db_name="$PG_DB_NAME" \
  -c "SELECT 1 FROM pg_database WHERE datname = :'db_name';" 2>/dev/null || true)"
if [ "$DB_EXISTS" != "1" ]; then
  sudo -u postgres psql -v ON_ERROR_STOP=1 -q \
    -c "CREATE DATABASE \"${PG_DB_NAME}\" OWNER \"${PG_APP_USER}\";"
  echo "  Banco '${PG_DB_NAME}' criado com proprietário '${PG_APP_USER}'."
else
  sudo -u postgres psql -v ON_ERROR_STOP=1 -q \
    -c "ALTER DATABASE \"${PG_DB_NAME}\" OWNER TO \"${PG_APP_USER}\";"
  echo "  Banco '${PG_DB_NAME}' já existe (proprietário garantido: '${PG_APP_USER}')."
fi

sudo -u postgres psql -v ON_ERROR_STOP=1 -d "$PG_DB_NAME" -q <<SQL
ALTER SCHEMA public OWNER TO "${PG_APP_USER}";
CREATE EXTENSION IF NOT EXISTS pgcrypto;
SQL
echo "  Extensão pgcrypto e permissões do schema public configuradas."

# --- 3. Arquivo .env (nunca sobrescreve sem backup; permissão 0600) ---
echo ""
echo "[3/6] Configurando arquivo .env..."
if [ "$ENV_EXISTED" -eq 1 ]; then
  ENV_BACKUP="${ENV_FILE}.bak.$(date +%Y%m%d-%H%M%S)"
  ( umask 077; cp -p "$ENV_FILE" "$ENV_BACKUP" )
  chmod 600 "$ENV_BACKUP"
  [ -n "$RUN_USER" ] && chown "$RUN_USER:$RUN_USER" "$ENV_BACKUP" 2>/dev/null || true
  echo "  Backup de .env existente salvo em: ${ENV_BACKUP}"
fi

if [ "$WRITE_NEW_ENV" -eq 1 ]; then
  (
    umask 077
    cat > "$ENV_FILE" <<EOF
# Gerado por scripts/install-all.sh — mantenha permissão 600 (contém credenciais)
ARTEX_PG_DSN="host=127.0.0.1 port=5432 user=${PG_APP_USER} password=${PG_PASSWORD} dbname=${PG_DB_NAME} sslmode=disable"
ARTEX_BIND_ADDR="127.0.0.1"
ARTEX_API_ADDR=":8787"
ARTEX_PROXY_ADDR="127.0.0.1:8788"
AUTOPENTEST_API="http://127.0.0.1:8787"
ARTEX_UPDATE_REPO=""
ARTEX_RELEASE_REPO=""
NEXT_PUBLIC_ARTEX_REPO=""
ARTEX_BACKUP_PASSPHRASE=""
ANTHROPIC_API_KEY=""
OPENAI_API_KEY=""
GEMINI_API_KEY=""
NVIDIA_API_KEY=""
ARTEX_LLM_PROVIDER=""
ARTEX_LLM_MODEL=""
ARTEX_LLM_BASE_URL=""
ARTEX_LLM_PROXY=""
ARTEX_SANDBOX_MODE="local"
ARTEX_SANDBOX_IMAGE="ruoji6/artex-sandbox:latest"
ARTEX_SANDBOX_ALLOW_NET_RAW="false"
ARTEX_SANDBOX_MEMORY_MB="2048"
ARTEX_SANDBOX_CPUS="2"
ARTEX_SANDBOX_PIDS_LIMIT="256"
ARTEX_SANDBOX_SHM_MB="512"
ARTEX_SANDBOX_AUTO_STOP="true"
ARTEX_PROXY_BLOCK_PRIVATE="false"
ARTEX_PROXY_PROTECT_IPS=""
ARTEX_MEMORY_LIMIT="4g"
ARTEX_TOOL_MEMORY_LIMIT_MB="2048"
ARTEX_TOOL_TIMEOUT_S="120"
ARTEX_TOOL_PIDS_LIMIT="256"
NEXT_PUBLIC_MOCK="0"
EOF
  )
  chmod 600 "$ENV_FILE"
  [ -n "$RUN_USER" ] && chown "$RUN_USER:$RUN_USER" "$ENV_FILE" 2>/dev/null || true
  echo "  Arquivo .env criado com permissão 600 em: ${ENV_FILE}"
else
  chmod 600 "$ENV_FILE"
  echo "  Arquivo .env existente preservado (use ARTEX_OVERWRITE_ENV=1 para regenerar)."
fi

# --- 4. Compilar binário único (frontend embutido + backend Go) ---
echo ""
echo "[4/6] Compilando ARTEX (binário único com frontend embutido)..."
if [ ! -x "$ARTEX_DIR/artex" ] || [ "${ARTEX_REBUILD:-0}" = "1" ]; then
  if [ -n "$RUN_USER" ]; then
    sudo -u "$RUN_USER" env ARTEX_OUTPUT="$ARTEX_DIR/artex" bash "$ARTEX_DIR/build.sh"
  else
    ARTEX_OUTPUT="$ARTEX_DIR/artex" bash "$ARTEX_DIR/build.sh"
  fi
  echo "  Binário compilado: $ARTEX_DIR/artex"
else
  echo "  Binário ./artex já existe (use ARTEX_REBUILD=1 ou ./build.sh para recompilar)."
fi

# --- 5. Nginx + HTTPS ---
echo ""
echo "[5/6] Configurando Nginx com HTTPS..."
if [ "${ARTEX_SKIP_NGINX:-0}" = "1" ]; then
  echo "  Nginx ignorado (ARTEX_SKIP_NGINX=1)."
else
  bash "$ARTEX_DIR/scripts/install-nginx.sh"
fi

# --- 6. UFW (opcional) ---
echo ""
echo "[6/6] Configurando firewall UFW (opcional)..."
if [ "${ARTEX_SKIP_UFW:-0}" = "1" ]; then
  echo "  UFW ignorado (ARTEX_SKIP_UFW=1)."
elif command -v ufw >/dev/null 2>&1; then
  ufw default deny incoming 2>/dev/null || true
  ufw default allow outgoing 2>/dev/null || true
  ufw allow 22/tcp 2>/dev/null || true
  ufw logging low 2>/dev/null || true
  echo "  Regras base do UFW aplicadas (verifique com 'sudo ufw status' antes de ativar)."
else
  echo "  UFW não instalado; pulando."
fi

echo ""
echo "================================================================="
echo "  Instalação concluída com sucesso!"
echo ""
echo "  Próximos passos:"
echo "    1. (Opcional) Edite .env para definir ARTEX_BACKUP_PASSPHRASE"
echo "       e chaves de API LLM (ou configure pela interface web)."
echo "    2. Carregue o ambiente e inicie o ARTEX em produção:"
echo "         set -a && source .env && set +a"
echo "         ./start.sh"
echo "       (Para recompilar no futuro: ARTEX_OUTPUT=./artex ./build.sh && ./start.sh)"
echo "    3. Ou execute em modo desenvolvimento (hot-reload):"
echo "         set -a && source .env && set +a"
echo "         ./dev.sh"
echo "    4. Acesse: https://localhost (via Nginx) ou http://127.0.0.1:8787"
echo ""
echo "  Nota: o certificado TLS local é self-signed — aceite o aviso no navegador."
echo "================================================================="
