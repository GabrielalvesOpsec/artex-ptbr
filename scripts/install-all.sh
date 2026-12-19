#!/usr/bin/env bash
# =============================================================================
# ARTEX (fork pt-BR) - Instalação completa em bare metal
# Execute como root: sudo bash install-all.sh
# =============================================================================
set -euo pipefail

ARTEX_DIR="/home/kali/Imagens/artex-ptbr/source"
cd "$ARTEX_DIR" || { echo "ERRO: não consegui entrar em $ARTEX_DIR"; exit 1; }

echo "================================================================="
echo "  ARTEX pt-BR - Instalação completa"
echo "================================================================="
echo ""

# --- 1. Verificar dependências ---
echo "[1/6] Verificando dependências..."
command -v go >/dev/null 2>&1 || { echo "ERRO: Go não encontrado"; exit 1; }
command -v node >/dev/null 2>&1 || { echo "ERRO: Node.js não encontrado"; exit 1; }
command -v psql >/dev/null 2>&1 || { echo "ERRO: PostgreSQL client não encontrado"; exit 1; }
command -v nginx >/dev/null 2>&1 || { echo "AVISO: Nginx não encontrado, será instalado"; }

echo "  Go: $(go version)"
echo "  Node: $(node --version)"
echo "  Nginx: $(nginx -v 2>&1 || echo 'será instalado')"

# --- 2. Banco de dados ---
echo ""
echo "[2/6] Configurando PostgreSQL..."
if ! sudo -u postgres psql -c "SELECT 1" >/dev/null 2>&1; then
  echo "ERRO: não consigo acessar o PostgreSQL como usuário postgres."
  echo "      Certifique-se de que o Postgres está rodando e acessível."
  exit 1
fi

sudo -u postgres createdb artex 2>/dev/null || echo "  Banco 'artex' já existe."

# Definir senha do postgres (alterar para uma senha forte em produção)
PG_PASSWORD="artex123"
sudo -u postgres psql -c "ALTER USER postgres PASSWORD '${PG_PASSWORD}';"
echo "  Senha do postgres definida: ${PG_PASSWORD}"

# --- 3. Variáveis de ambiente ---
echo ""
echo "[3/6] Criando arquivo .env..."
cat > .env <<EOF
ARTEX_PG_DSN="host=127.0.0.1 port=5432 user=postgres password=${PG_PASSWORD} dbname=artex sslmode=disable"
ARTEX_BIND_ADDR="127.0.0.1"
ARTEX_API_ADDR=":8787"
ARTEX_PROXY_ADDR="127.0.0.1:8788"
ARTEX_UPDATE_REPO=""
ARTEX_RELEASE_REPO=""
NEXT_PUBLIC_ARTEX_REPO=""
AUTOPENTEST_API="http://localhost:8787"
ARTEX_BACKUP_PASSPHRASE=""
ANTHROPIC_API_KEY=""
OPENAI_API_KEY=""
GEMINI_API_KEY=""
ARTEX_LLM_PROVIDER=""
ARTEX_LLM_MODEL=""
ARTEX_LLM_BASE_URL=""
ARTEX_LLM_PROXY=""
ARTEX_SANDBOX_MODE="docker"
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
echo "  .env criado em $ARTEX_DIR/.env"
echo "  AVISO: Edite .env para definir ARTEX_BACKUP_PASSPHRASE e ARTEX_UPDATE_REPO"

# --- 4. Compilar backend ---
echo ""
echo "[4/6] Compilando backend Go..."
if [ ! -x "./artex" ]; then
  go build -o artex ./cmd/artex
  echo "  Backend compilado: ./artex"
else
  echo "  Backend já existe, pulando compilação."
fi

# --- 5. Nginx + HTTPS ---
echo ""
echo "[5/6] Configurando Nginx com HTTPS..."
if ! command -v nginx >/dev/null 2>&1; then
  apt-get update -y && apt-get install -y nginx
fi

mkdir -p /etc/nginx/ssl
openssl req -x509 -nodes -days 365 -newkey rsa:2048 \
  -keyout /etc/nginx/ssl/artex.key \
  -out /etc/nginx/ssl/artex.crt \
  -subj "/C=BR/ST=SP/L=Sao Paulo/O=ARTEX Local/CN=localhost" 2>/dev/null
chmod 600 /etc/nginx/ssl/artex.key
chmod 644 /etc/nginx/ssl/artex.crt

cp "$ARTEX_DIR/nginx/artex.conf" /etc/nginx/sites-available/artex
ln -sf /etc/nginx/sites-available/artex /etc/nginx/sites-enabled/artex
rm -f /etc/nginx/sites-enabled/default

nginx -t
systemctl reload nginx
systemctl enable nginx
echo "  Nginx configurado. Acesse: https://localhost"

# --- 6. UFW ---
echo ""
echo "[6/6] Configurando UFW..."
ufw default deny incoming 2>/dev/null || true
ufw default allow outgoing 2>/dev/null || true
ufw allow 22/tcp 2>/dev/null || true
ufw logging low 2>/dev/null || true
echo "  UFW configurado (pode exigir 'sudo ufw enable' se não estiver ativo)."

echo ""
echo "================================================================="
echo "  Instalação concluída!"
echo ""
echo "  Próximos passos:"
echo "    1. Edite .env se quiser definir ARTEX_BACKUP_PASSPHRASE"
echo "    2. Execute: export ARTEX_PG_DSN=\"host=127.0.0.1 port=5432 user=postgres password=${PG_PASSWORD} dbname=artex sslmode=disable\""
echo "    3. Execute: artex dev"
echo "    4. Acesse: https://localhost"
echo "    5. Depois de subir, execute: sudo -u postgres psql -d artex -f db/translate-ptbr-dynamic.sql"
echo ""
echo "  Atenção: certificado SSL é self-signed — aceite o aviso no navegador."
echo "================================================================="
