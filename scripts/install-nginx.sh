#!/usr/bin/env bash
# =============================================================================
# Instalação e configuração do Nginx + HTTPS para ARTEX (fork pt-BR)
# =============================================================================
# Execute como root (sudo):
#   sudo bash install-nginx.sh
# =============================================================================

set -euo pipefail

ARTEX_DIR="/home/kali/Imagens/artex-ptbr/source"
NGINX_CONF_SRC="$ARTEX_DIR/nginx/artex.conf"
NGINX_CONF_DST="/etc/nginx/sites-available/artex"
SSL_DIR="/etc/nginx/ssl"

echo "[nginx-ARTEX] Instalando Nginx (se necessário)..."
if ! command -v nginx >/dev/null 2>&1; then
  apt-get update -y && apt-get install -y nginx
fi

echo "[nginx-ARTEX] Gerando certificado SSL self-signed..."
mkdir -p "$SSL_DIR"
openssl req -x509 -nodes -days 365 -newkey rsa:2048 \
  -keyout "$SSL_DIR/artex.key" \
  -out "$SSL_DIR/artex.crt" \
  -subj "/C=BR/ST=SP/L=Sao Paulo/O=ARTEX Local/CN=localhost" 2>/dev/null
chmod 600 "$SSL_DIR/artex.key"
chmod 644 "$SSL_DIR/artex.crt"

echo "[nginx-ARTEX] Copiando configuração do Nginx..."
cp "$NGINX_CONF_SRC" "$NGINX_CONF_DST"

echo "[nginx-ARTEX] Habilitando site e removendo default..."
ln -sf "$NGINX_CONF_DST" /etc/nginx/sites-enabled/artex
rm -f /etc/nginx/sites-enabled/default

echo "[nginx-ARTEX] Testando configuração..."
nginx -t

echo "[nginx-ARTEX] Recarregando Nginx..."
systemctl reload nginx

echo "[nginx-ARTEX] Habilitando Nginx para iniciar no boot..."
systemctl enable nginx

echo ""
echo "================================================================="
echo "  Nginx configurado com HTTPS (self-signed)"
echo "  Acesse: https://localhost"
echo "  Atenção: certificado self-signed — aceite o aviso no navegador."
echo ""
echo "  Para produção com Let's Encrypt (domínio real):"
echo "    apt install certbot python3-certbot-nginx"
echo "    certbot --nginx -d seudominio.com.br"
echo "================================================================="
