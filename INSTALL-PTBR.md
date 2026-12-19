# ARTEX (fork pt-BR) - Guia de Instalação Completa

Este guia instala o ARTEX em bare metal com:
- PostgreSQL (banco de dados)
- Backend Go (porta 8787)
- Frontend Next.js em português do Brasil (porta 3000)
- Nginx com HTTPS (self-signed para localhost)
- UFW configurado
- Skills de exemplo em português
- Script SQL para tradução dinâmica de agentes/MCPs no banco

---

## 1. Pré-requisitos

Você já tem:
- Go 1.27.5
- Node.js 24 + corepack
- PostgreSQL 18 (instalado e habilitado)
- Nginx 1.30.6

---

## 2. Criar banco de dados e senha do postgres

```bash
# O banco 'artex' já existe. Se precisar recriar:
sudo -u postgres createdb artex

# Definir senha do postgres (ajuste 'artex123' para uma senha forte)
sudo -u postgres psql -c "ALTER USER postgres PASSWORD 'artex123';"
```

---

## 3. Configurar variáveis de ambiente

```bash
cd /home/kali/Imagens/artex-ptbr/source
cp .env.example .env
nano .env
```

Edite pelo menos:
- `ARTEX_PG_DSN` — com a senha do postgres que você definiu
- `ARTEX_BACKUP_PASSPHRASE` — ≥12 caracteres não-brancos (para backups cifrados)
- `ARTEX_UPDATE_REPO` — deixe vazio ou aponte para o SEU fork no GitHub

---

## 4. Instalar Nginx com HTTPS

```bash
# Execute como root:
sudo bash scripts/install-nginx.sh
```

Este script:
- Instala o Nginx (se não estiver)
- Gera certificado SSL self-signed
- Copia a configuração do Nginx
- Recarrega o Nginx

Acesse: **https://localhost** (aceite o aviso de certificado self-signed)

> Para produção com domínio real, use Let's Encrypt:
> ```bash
> sudo apt install certbot python3-certbot-nginx
> sudo certbot --nginx -d seudominio.com.br
> ```

---

## 5. Configurar UFW (firewall)

```bash
sudo ufw default deny incoming
sudo ufw default allow outgoing
sudo ufw allow 22/tcp          # SSH (ajuste se necessário)
sudo ufw logging low
sudo ufw enable
sudo systemctl enable --now ufw
```

**Nunca** abra as portas 8787 (backend) nem 8788 (proxy) para a LAN ou internet.

---

## 6. Iniciar o ARTEX

```bash
cd /home/kali/Imagens/artex-ptbr/source
export ARTEX_PG_DSN="host=127.0.0.1 port=5432 user=postgres password=artex123 dbname=artex sslmode=disable"
artex dev
```

Acesse: **https://localhost** (pelo Nginx) ou **http://localhost:3000** (direto)

Na primeira vez, defina a senha de login (≥8 caracteres).

---

## 7. Traduzir conteúdo dinâmico (agentes e MCPs no banco)

Após o ARTEX subir pela primeira vez, execute o SQL para traduzir nomes/descrições de agentes e MCPs:

```bash
sudo -u postgres psql -d artex -f db/translate-ptbr-dynamic.sql
```

---

## 8. Skills de exemplo (já incluídas)

As seguintes skills estão em `/home/kali/Imagens/artex-ptbr/source/skills/` em português do Brasil:
- `api-recon` — Mapeamento de APIs e rotas
- `codeaudit` — Revisão de código-fonte
- `bbot-recon` — Reconhecimento de subdomínios
- `patch-diff` — Análise de patches de fornecedor
- `playwright-cli` — Automação de navegador

Elas aparecem automaticamente na página System → Skills.

---

## 9. MCPs recomendados

Veja `docs/MCPS-PTBR.md` para a lista completa de servidores MCP comunitários e como adicioná-los.

Principais opções:
- **brasalabs6/artex-mcp** (Go, 17 tools) — https://github.com/brasalabs6/artex-mcp
- **Dhl26/artex-mcp-server** (Python, AGPL-3.0) — https://github.com/Dhl26/artex-mcp-server
- **JoasASantos/artex-arsenal-kit** (29 skills + 10 MCPs) — https://github.com/JoasASantos/artex-arsenal-kit

---

## 10. Segurança resumida

| Medida | Como aplicar |
|--------|-------------|
| HTTPS | Nginx com certificado self-signed (localhost) ou Let's Encrypt (produção) |
| UFW | `default deny incoming`, `default allow outgoing`, nunca abrir 8787/8788 |
| Cookie seguro | Só ativo em HTTPS (via Nginx com `X-Forwarded-Proto: https`) |
| `config.json` | `chmod 600 config.json` |
| Backups cifrados | `ARTEX_BACKUP_PASSPHRASE` (≥12 chars) |
| Update fail-closed | `ARTEX_UPDATE_REPO` vazio ou apenas SEU fork |
| SSRF | `ARTEX_PROXY_BLOCK_PRIVATE=true` (opcional) |

---

## 11. Comandos úteis

```bash
artex              # apenas backend (:8787)
artex dev          # backend + frontend (:3000)
artex --help       # ajuda
sudo nginx -t      # testar config Nginx
sudo systemctl reload nginx  # recarregar Nginx
sudo ufw status verbose  # verificar UFW
```

---

## ⚠️ Avisos legais

- Use apenas contra alvos que você possui ou que te deram autorização por escrito (programas de bug bounty dentro do escopo).
- Não coloque senhas reais, chaves de API de clientes ou dados sensíveis nos prompts/tasks.
- O software está sob licença AGPL-3.0. Se você criar um fork público ou hospedar um serviço, deve disponibilizar o código-fonte correspondente.
