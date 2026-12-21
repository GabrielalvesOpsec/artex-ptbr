# ARTEX (fork PT-BR) — Guia de Instalação Completa

Este guia cobre a instalação e o endurecimento operacional do **ARTEX (fork PT-BR & Hardened)** em **bare-metal (Linux)** e via **Docker Compose**, incluindo:

- Banco de dados **PostgreSQL** com role dedicada sem privilégios de superusuário
- **Binário único** (backend Go em `127.0.0.1:8787` com frontend Next.js em Português do Brasil embutido) ou modo desenvolvimento com hot-reload (`./dev.sh`)
- Proxy reverso **Nginx com HTTPS** (TLS 1.2/1.3, cabeçalhos de segurança e suporte a SSE/WebSocket)
- Firewall **UFW** mantendo portas internas restritas ao loopback
- **13 skills** prontas em Português do Brasil (`skills/`) e guia de servidores MCP (`docs/MCPS-PTBR.md`)

---

## 1. Pré-requisitos

### Para instalação em bare-metal

- **Linux** (amd64 ou arm64)
- **Go 1.26+** (compatível com `go.mod`)
- **Node.js 20+** e **npm** (para compilar o frontend Next.js)
- **PostgreSQL 15+** em execução local
- **OpenSSL** (para geração de senhas fortes e certificado TLS local)
- **Nginx** e **UFW** *(opcionais, recomendados para acesso via HTTPS e controle de firewall)*

### Para instalação via Docker Compose

- **Docker Engine** e **Docker Compose v2** (`docker compose`)
- **Go 1.26+** e **Node.js 20+** *(apenas para compilar a imagem local deste fork PT-BR)*

---

## 2. Opção A — Instalação Automatizada em Bare-Metal (Recomendada)

A partir da raiz do repositório clonado:

```bash
git clone <URL_DO_SEU_FORK> artex-ptbr
cd artex-ptbr

sudo bash scripts/install-all.sh
```

O script `scripts/install-all.sh` é portável (detecta o diretório automaticamente) e executa de forma segura:

1. Cria uma role dedicada no PostgreSQL (`artex`, sem privilégios de superusuário — **nunca** altera a senha da conta `postgres`) com senha aleatória forte gerada via `openssl rand -hex 24`.
2. Cria o banco `artex` pertencente à role `artex` e habilita a extensão `pgcrypto`.
3. Gera `.env` com `umask 077` / `chmod 600` (preservando backup `.env.bak.<timestamp>` se já existir).
4. Compila o binário único `./artex` (frontend PT-BR embutido + backend Go) via `./build.sh`.
5. Configura o **Nginx com HTTPS** (self-signed para `localhost`) via `scripts/install-nginx.sh`.
6. Aplica regras base conservadoras no **UFW** (se instalado).

Variáveis opcionais aceitas pelo instalador:

- `ARTEX_PG_USER=artex` / `ARTEX_PG_DB=artex` / `ARTEX_PG_PASSWORD=...`
- `ARTEX_OVERWRITE_ENV=1` (regenera `.env` preservando backup)
- `ARTEX_REBUILD=1` (força recompilação de `./artex`)
- `ARTEX_SKIP_NGINX=1` / `ARTEX_SKIP_UFW=1`

Para iniciar após o instalador concluir:

```bash
set -a && source .env && set +a
./start.sh
```

Acesse **https://localhost** (via Nginx) ou **http://127.0.0.1:8787** (direto em loopback).

---

## 3. Opção B — Instalação Manual em Bare-Metal

### 3.1 Criar role dedicada e banco de dados no PostgreSQL

Gere uma senha forte (nunca reutilize senhas fracas nem use a conta `postgres` para a aplicação):

```bash
PG_PASS="$(openssl rand -hex 24)"
echo "Guarde esta senha com segurança: ${PG_PASS}"
```

Crie a role dedicada sem privilégios de superusuário e o banco `artex`:

```bash
sudo -u postgres psql -v ON_ERROR_STOP=1 <<SQL
CREATE ROLE artex LOGIN NOSUPERUSER NOCREATEDB NOCREATEROLE NOREPLICATION PASSWORD '${PG_PASS}';
CREATE DATABASE artex OWNER artex;
SQL

sudo -u postgres psql -v ON_ERROR_STOP=1 -d artex <<SQL
ALTER SCHEMA public OWNER TO artex;
CREATE EXTENSION IF NOT EXISTS pgcrypto;
SQL
```

### 3.2 Configurar `.env` (ou `config.json`) com permissões restritas

```bash
cp .env.example .env
chmod 600 .env
nano .env
```

Ajuste no mínimo:

- `ARTEX_PG_DSN="host=127.0.0.1 port=5432 user=artex password=<SUA_SENHA_FORTE> dbname=artex sslmode=disable"`
- `ARTEX_BIND_ADDR="127.0.0.1"` *(mantenha em loopback)*
- `ARTEX_SANDBOX_MODE="local"` *(ou `docker` caso utilize sandboxes em contêiner)*
- `ARTEX_BACKUP_PASSPHRASE` — frase-senha forte com **≥12 caracteres não-brancos** para backups cifrados (`AES-256-GCM + PBKDF2`)
- `ARTEX_UPDATE_REPO` — deixe vazio (atualização *fail-closed*) ou aponte exclusivamente para `owner/repo` do seu próprio fork

Caso prefira usar `config.json` no lugar de `ARTEX_PG_DSN`:

```bash
cp config.example.json config.json
chmod 600 config.json
nano config.json
```

> **Permissões obrigatórias:** mantenha sempre `chmod 600 .env config.json` (e `chmod 600 jwt.key` após a primeira execução), pois esses arquivos armazenam credenciais e segredos de assinatura.

### 3.3 Compilar e iniciar o ARTEX

**Produção (binário único com frontend PT-BR embutido — recomendado):**

```bash
ARTEX_OUTPUT=./artex ./build.sh

set -a && source .env && set +a
./start.sh
```

> Use sempre `./start.sh` (supervisor) em vez de `./artex` diretamente para garantir reinício automático durante restauração de backups e atualizações.

**Modo desenvolvimento (backend `:8787` + proxy `:8788` + Next.js `:3000` com hot-reload):**

```bash
set -a && source .env && set +a
./dev.sh
```

---

## 4. Opção C — Instalação com Docker Compose (Sandbox Isolado)

A implantação via Docker Compose oferece o maior nível de isolamento (`postgres`, `docker-socket-proxy`, `artex`, `artex-gateway` transparente e sandboxes `artex-sandbox` não-root sem `CAP_NET_RAW`).

### 4.1 Build local da imagem deste fork PT-BR

```bash
# 1. Compilar o binário Linux para a arquitetura do host (linux/amd64 ou linux/arm64)
ARTEX_OUTPUT=dist/amd64/artex ./build.sh --target linux/amd64

# 2. Construir a imagem Docker local do plano de controle
docker build -t artex-ptbr:local .

# 3. Preparar o .env com permissão 0600
cp .env.example .env
chmod 600 .env
```

Edite `.env` definindo:

- `ARTEX_IMAGE=artex-ptbr` e `ARTEX_TAG=local`
- `POSTGRES_PASSWORD` e `ARTEX_PG_APP_PASSWORD` (gerados com `openssl rand -hex 24`)
- `ARTEX_HOST_DATA_DIR` (caminho absoluto de `./data` no host, ex.: `$(pwd)/data`)
- `ARTEX_DOCKER_PROXY_TOKEN` e `ARTEX_GATEWAY_TOKEN` (gerados com `openssl rand -hex 32`)
- `ARTEX_BACKUP_PASSPHRASE` *(opcional, ≥12 caracteres)*

Inicie os serviços:

```bash
docker compose up -d
```

> Também é possível usar o assistente interativo `./install.sh` (ou `./install.sh --docker --yes`) para preencher automaticamente os tokens e segredos no `.env` antes de ajustar `ARTEX_IMAGE`/`ARTEX_TAG`.

---

## 5. Configurar Nginx com HTTPS

Para servir o ARTEX com HTTPS (necessário para o atributo `Secure` nos cookies `HttpOnly` em produção):

```bash
sudo bash scripts/install-nginx.sh
```

O script:
- Instala `nginx` e `openssl` se necessário;
- Gera um certificado TLS self-signed (`RSA 2048` com SAN para `localhost`, `127.0.0.1` e `::1`) com chave privada em `0600`;
- Instala [`nginx/artex.conf`](nginx/artex.conf) apontando por padrão para `127.0.0.1:8787` (com suporte a SSE sem bufferização, WebSocket e cabeçalhos de segurança consistentes em todos os blocos `location`);
- Valida com `nginx -t` e recarrega o serviço.

Acesse **https://localhost** e aceite o aviso de certificado autossinado em ambiente local.

> **Produção com domínio real (Let's Encrypt):**
> ```bash
> sudo apt-get install -y certbot python3-certbot-nginx
> sudo certbot --nginx -d seudominio.com.br
> ```
> Em seguida, descomente a linha `Strict-Transport-Security` (HSTS) na configuração do Nginx em `/etc/nginx/sites-available/artex` (ou `/etc/nginx/conf.d/artex.conf`) e recarregue com `sudo nginx -t && sudo systemctl reload nginx`.

---

## 6. Configurar Firewall (UFW)

```bash
sudo ufw default deny incoming
sudo ufw default allow outgoing
sudo ufw allow 22/tcp          # SSH (ajuste se usar outra porta)
# Caso publique o Nginx HTTPS para acesso remoto autorizado:
# sudo ufw allow 443/tcp
sudo ufw logging low
sudo ufw enable
sudo systemctl enable --now ufw
```

> **Nunca** abra as portas `8787` (plano de controle) nem `8788` (proxy MITM de gravação) para a LAN ou internet.

---

## 7. Primeiro Acesso e Configuração Inicial

1. Abra **https://localhost** (via Nginx) ou **http://127.0.0.1:8787** (loopback).
2. Na primeira visita, o ARTEX redireciona automaticamente para `/setup` para definir a senha de administrador (≥8 caracteres).
3. O esquema do banco (`db/schema.sql`) e os dados padrão são aplicados automaticamente de forma idempotente na inicialização — **não é necessário executar scripts SQL manuais**.
4. Configure um ou mais provedores de LLM em **Sistema → LLM** (Anthropic, OpenAI, Gemini ou NVIDIA NIM) ou via variáveis de ambiente no `.env`.
5. O idioma padrão da interface é **Português (Brasil)** (`pt-BR`), com opção de alternar para inglês ou chinês simplificado no seletor do cabeçalho.

---

## 8. Skills Incluídas (`skills/`)

As **13 skills** em Português do Brasil presentes no diretório `skills/` do repositório são carregadas automaticamente e exibidas em **Sistema → Skills**:

1. `api-recon` — Reconhecimento completo de APIs web, rotas frontend, parâmetros e gatilhos de UI (estático + runtime + árvore de permissões)
2. `bbot-recon` — Reconhecimento de subdomínios, registros DNS, CNAMEs pendentes e superfície externa
3. `codeaudit` — Auditoria estática de código-fonte (caixa branca) e revisão de controle de acesso
4. `iot-camera-recon` — Inventário e auditoria defensiva de câmeras IP e serviços RTSP/ONVIF/HTTP
5. `nmap-recon` — Descoberta controlada de hosts, portas TCP/UDP, serviços e versões com Nmap
6. `nuclei-scan` — Varredura direcionada de CVEs, exposições e configurações incorretas com Nuclei
7. `patch-diff` — Análise comparativa de patches de segurança, causa raiz e caça a variantes
8. `playwright-cli` — Automação de navegador, snapshots, mock de rede, tracing e vídeo via Playwright CLI
9. `scopesentry` — Gestão e consulta de ativos/varreduras na plataforma ScopeSentry via MCP (`mcps: ScopeSentry`)
10. `secret-scan` — Detecção de segredos, tokens e credenciais expostas com Gitleaks e TruffleHog
11. `sqli-testing` — Detecção e validação controlada de injeção de SQL com SQLMap
12. `web-auth-testing` — Auditoria de autenticação, cookies de sessão, JWT e controle de acesso (IDOR/BOLA/BFLA)
13. `web-fuzzing` — Descoberta calibrada de diretórios, rotas ocultas, arquivos e parâmetros HTTP com `ffuf`/`feroxbuster`

---

## 9. Servidores MCP Recomendados

Consulte [`docs/MCPS-PTBR.md`](docs/MCPS-PTBR.md) para instruções detalhadas sobre:

- Como conectar servidores MCP externos em **Sistema → MCP** (`context7`, `memory`, `fetch`, `semgrep`, `burp`/`caido`, `ScopeSentry`, bridges de engenharia reversa etc.);
- Como expor o endpoint MCP nativo do ARTEX (`/mcp`) com tokens Bearer com escopos e allowlist de IP em **Sistema → Configurações → Servidor MCP**;
- Projetos comunitários compatíveis (`brasalabs6/artex-mcp`, `Dhl26/artex-mcp-server`, `JoasASantos/artex-arsenal-kit`).

---

## 10. Checklist Resumido de Segurança

| Medida | Como aplicar / comportamento padrão |
|---|---|
| **Bind em loopback** | `ARTEX_BIND_ADDR=127.0.0.1` (padrão); acesse via Nginx HTTPS ou túnel SSH |
| **Cookies `HttpOnly` + CSRF** | Sessões web usam cookie `HttpOnly` (`Secure` atrás de HTTPS com `X-Forwarded-Proto: https`) + verificação de `Origin`/`Sec-Fetch-Site` em rotas mutáveis `/api/` |
| **Permissões de arquivos** | `chmod 600 .env config.json jwt.key` |
| **Banco com privilégio mínimo** | Role dedicada `artex` (`NOSUPERUSER`) gerada com senha forte (`openssl rand -hex 24`) |
| **Scrubbing de segredos** | Chaves de LLM, nuvem e tokens genéricos são removidos do ambiente dos subprocessos (`toolguard`) |
| **Sandbox e `NET_RAW`** | Falha fechada (*fail-closed*), `egress guard` ativo no modo local e `ARTEX_SANDBOX_ALLOW_NET_RAW=false` |
| **Proxy e anti-SSRF** | Verificação TLS em upstream HTTPS + DNS pinning; opcionalmente `ARTEX_PROXY_BLOCK_PRIVATE=true` para bloquear também redes RFC1918 |
| **Backups cifrados** | Defina `ARTEX_BACKUP_PASSPHRASE` (≥12 caracteres) para criptografia autenticada `AES-256-GCM + PBKDF2` |
| **Atualização *fail-closed*** | Mantenha `ARTEX_UPDATE_REPO` vazio ou configurado apenas para o seu fork |
| **Cabeçalhos HTTP** | Enviados nativamente pelo servidor Go e reforçados em todos os blocos do `nginx/artex.conf` |

---

## 11. Comandos Úteis

```bash
# Compilar binário único (frontend PT-BR embutido + backend Go)
ARTEX_OUTPUT=./artex ./build.sh

# Iniciar em produção (com supervisor para backup/restore/update)
set -a && source .env && set +a && ./start.sh

# Iniciar em modo desenvolvimento (backend :8787 + proxy :8788 + frontend :3000)
set -a && source .env && set +a && ./dev.sh

# Redefinir senha de administrador se necessário
./reset-password.sh

# Validar e recarregar o Nginx
sudo nginx -t && sudo systemctl reload nginx

# Verificar status do firewall UFW
sudo ufw status verbose
```

---

## Aviso Legal e Licença

- Utilize o ARTEX **exclusivamente** em ambientes próprios/de laboratório ou contra alvos com **autorização explícita e documentada** (incluindo programas oficiais de Bug Bounty/VDP respeitando rigorosamente o escopo e as regras).
- Não armazene senhas reais de terceiros, segredos de produção ou dados pessoais sensíveis em prompts ou tarefas sem controles apropriados.
- Este projeto é licenciado sob **GNU AGPL-3.0** ([`LICENSE`](LICENSE)). Ao distribuir modificações ou disponibilizar uma versão modificada como serviço em rede, você deve fornecer o código-fonte correspondente sob a mesma licença.
