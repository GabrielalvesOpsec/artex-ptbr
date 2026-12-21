#!/usr/bin/env bash
# =============================================================================
# Instalação e configuração do Nginx + HTTPS para ARTEX (fork pt-BR)
# =============================================================================
# Execute como root (sudo) a partir de qualquer diretório:
#   sudo bash scripts/install-nginx.sh
#
# Variáveis opcionais:
#   ARTEX_SSL_CN=localhost        CN do certificado self-signed (padrão: localhost)
#   ARTEX_FORCE_REGEN_CERT=1      Força regeneração de certificado já existente
# =============================================================================
set -euo pipefail

if [ "$(id -u)" -ne 0 ]; then
  echo "ERRO: execute este script como root (ex.: sudo bash scripts/install-nginx.sh)." >&2
  exit 1
fi

ARTEX_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
NGINX_CONF_SRC="$ARTEX_DIR/nginx/artex.conf"
SSL_DIR="/etc/nginx/ssl"
SSL_CN="${ARTEX_SSL_CN:-localhost}"

if [ ! -f "$NGINX_CONF_SRC" ]; then
  echo "ERRO: arquivo de configuração não encontrado: $NGINX_CONF_SRC" >&2
  exit 1
fi

echo "[nginx-ARTEX] Verificando Nginx e OpenSSL..."
if ! command -v nginx >/dev/null 2>&1 || ! command -v openssl >/dev/null 2>&1; then
  if command -v apt-get >/dev/null 2>&1; then
    apt-get update -y
    apt-get install -y nginx openssl
  else
    echo "ERRO: instale 'nginx' e 'openssl' com o gerenciador de pacotes da sua distribuição e tente novamente." >&2
    exit 1
  fi
fi

echo "[nginx-ARTEX] Configurando certificado TLS self-signed em ${SSL_DIR}..."
mkdir -p "$SSL_DIR"
if [ ! -f "$SSL_DIR/artex.key" ] || [ ! -f "$SSL_DIR/artex.crt" ] || [ "${ARTEX_FORCE_REGEN_CERT:-0}" = "1" ]; then
  (
    umask 077
    openssl req -x509 -nodes -days 365 -newkey rsa:2048 \
      -keyout "$SSL_DIR/artex.key" \
      -out "$SSL_DIR/artex.crt" \
      -subj "/C=BR/ST=SP/L=Sao Paulo/O=ARTEX Local/CN=${SSL_CN}" \
      -addext "subjectAltName=DNS:${SSL_CN},DNS:localhost,IP:127.0.0.1,IP:::1" 2>/dev/null
  )
  chmod 600 "$SSL_DIR/artex.key"
  chmod 644 "$SSL_DIR/artex.crt"
  echo "  Certificado self-signed gerado."
else
  chmod 600 "$SSL_DIR/artex.key"
  chmod 644 "$SSL_DIR/artex.crt"
  echo "  Certificado já existente preservado (use ARTEX_FORCE_REGEN_CERT=1 para regenerar)."
fi

echo "[nginx-ARTEX] Instalando configuração do Nginx..."
if [ -d /etc/nginx/sites-available ] && [ -d /etc/nginx/sites-enabled ]; then
  NGINX_CONF_DST="/etc/nginx/sites-available/artex"
  cp "$NGINX_CONF_SRC" "$NGINX_CONF_DST"
  ln -sf "$NGINX_CONF_DST" /etc/nginx/sites-enabled/artex
  rm -f /etc/nginx/sites-enabled/default
else
  NGINX_CONF_DST="/etc/nginx/conf.d/artex.conf"
  cp "$NGINX_CONF_SRC" "$NGINX_CONF_DST"
fi

echo "[nginx-ARTEX] Validando sintaxe do Nginx..."
nginx -t

echo "[nginx-ARTEX] Iniciando/recarregando serviço Nginx..."
if command -v systemctl >/dev/null 2>&1; then
  if systemctl is-active --quiet nginx; then
    systemctl reload nginx
  else
    systemctl start nginx
  fi
  systemctl enable nginx >/dev/null 2>&1 || true
else
  nginx -s reload 2>/dev/null || nginx
fi

echo ""
echo "================================================================="
echo "  Nginx configurado com HTTPS (self-signed)"
echo "  Configuração instalada em: ${NGINX_CONF_DST}"
echo "  Acesse: https://localhost"
echo "  Atenção: aceite o aviso do certificado self-signed no navegador."
echo ""
echo "  Inicie o ARTEX em produção (binário único):"
echo "    ./build.sh && ./start.sh"
echo ""
echo "  Ou em modo desenvolvimento (descomente o bloco dev no nginx/artex.conf):"
echo "    ./dev.sh"
echo ""
echo "  Para produção com domínio real (Let's Encrypt):"
echo "    sudo apt-get install -y certbot python3-certbot-nginx"
echo "    sudo certbot --nginx -d seudominio.com.br"
echo "    (depois descomente Strict-Transport-Security em ${NGINX_CONF_DST})"
echo "================================================================="
