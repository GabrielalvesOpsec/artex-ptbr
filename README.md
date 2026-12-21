<div align="center">

# ARTEX (PT-BR & Hardened)

**Sistema Multiagente de Avaliação de Segurança Autônoma — Fork em Português do Brasil com Endurecimento de Segurança**

*Backend em Go (com frontend Next.js embutido) + PostgreSQL + Sandbox Isolado*

**Português (Brasil)** | [English](README_EN.md) | [简体中文](README_ZH.md)

</div>

---

> **Sobre este fork:** Este repositório é um **fork em Português do Brasil com hardening de segurança** baseado no [RuoJi6/ARTEX](https://github.com/RuoJi6/ARTEX) (`v0.3.41`, originalmente derivado de [Autumn-27/ARTEX](https://github.com/Autumn-27/ARTEX)), mantendo integralmente o histórico de commits, os créditos ao projeto original e o licenciamento sob **GNU AGPL-3.0**.

## Destaques deste Fork

### 1. Endurecimento de Segurança (*Hardening*)

Além das correções de plano de controle e sandbox trazidas na base `v0.3.41`, este fork adiciona uma camada abrangente de defesa em profundidade:

| Camada | Melhoria implementada |
|---|---|
| **Sessão e CSRF** | Migração da autenticação de navegador para **cookies `HttpOnly`** (`SameSite=Lax`, `Secure` sob HTTPS), rejeição de tokens via query string e proteção contra **CSRF** (`Origin` / `Sec-Fetch-Site`) nas rotas mutáveis `/api/` autenticadas por cookie. |
| **Isolamento de Segredos (`toolguard`)** | *Scrubbing* automático de variáveis sensíveis (chaves de LLM — Anthropic, OpenAI, Gemini, NVIDIA — credenciais de nuvem e tokens genéricos) antes de iniciar qualquer subprocesso ou ferramenta. |
| **Proxy e Anti-SSRF (`traffic`)** | Verificação rigorosa de certificados TLS em proxies HTTPS upstream e **DNS pinning** de endereços já validados para eliminar condições de corrida (TOCTOU) de *DNS rebinding* e SSRF. |
| **Sandbox *Fail-Closed*** | Falha fechada (*fail-closed*) em erros de inicialização do sandbox, **egress guard** aplicado também no modo local e `CAP_NET_RAW` desabilitado por padrão (`ARTEX_SANDBOX_ALLOW_NET_RAW=false`) com `no-new-privileges`. |
| **Exposição de Rede** | Bind padrão restrito a **loopback (`127.0.0.1`)** tanto no Docker Compose quanto em bare-metal (`ARTEX_BIND_ADDR=127.0.0.1`), evitando exposição acidental das portas `:8787` e `:8788` em `0.0.0.0`. |
| **Atualização *Fail-Closed*** | Atualização online desabilitada por padrão caso `ARTEX_UPDATE_REPO` não aponte explicitamente para o repositório de releases do seu próprio fork. |
| **Backups Criptografados** | Suporte a criptografia autenticada **AES-256-GCM + PBKDF2** nos pacotes de backup (`.tar.zst`) ativada via `ARTEX_BACKUP_PASSPHRASE` (≥12 caracteres). |
| **Cabeçalhos HTTP de Segurança** | Envio nativo no servidor Go e no template Nginx HTTPS de `X-Content-Type-Options: nosniff`, `X-Frame-Options: DENY`, `Referrer-Policy`, `Permissions-Policy` e `Content-Security-Policy`. |
| **Redação e Dependências** | Redação robusta de strings de conexão PostgreSQL (DSN) em logs/mensagens de erro e atualização de dependências críticas (`golang.org/x/net`, `klauspost/compress`). |

### 2. Localização Completa em Português do Brasil (`pt-BR`)

- **Interface Web (Next.js)**: `pt-BR` como idioma padrão (com suporte preservado para alternância em tempo real para `en` e `zh-CN`), glossário técnico consistente de AppSec/Pentest e formatação regional de datas/horas.
- **Backend Go**: prompts de agentes, mensagens de erro da API, relatórios, notificações, auto-update e banners de inicialização revisados em PT-BR.
- **Infraestrutura e Scripts**: instaladores, scripts operacionais (`install.sh`, `start.sh`, `dev.sh`, `update.sh`, `reset-password.sh`), `.env.example` e configuração Nginx HTTPS documentados em PT-BR.
- **Skills e MCPs**: **13 skills** prontas em [`skills/`](skills/) e guia dedicado de servidores MCP em [`docs/MCPS-PTBR.md`](docs/MCPS-PTBR.md).

---

## Capturas de Tela

| Painel (Visão Geral / Consumo de Tokens / Atividade) | Lista de Tarefas |
| :---: | :---: |
| ![Painel](screenshots/dashboard.png) | ![Tarefas](screenshots/tasks.png) |

| Execução de Tarefa (Sessões / Chamadas de Ferramenta) | Grafo de Exploração |
| :---: | :---: |
| ![Execução](screenshots/sessions.png) | ![Grafo de Exploração](screenshots/graph.png) |

| Achados / Vulnerabilidades | Inventário de Ativos |
| :---: | :---: |
| ![Achados](screenshots/findings.png) | ![Ativos](screenshots/assets.png) |

| Grafo de Cobertura de Ativos (Layout Force-Directed · Destaque de Testados · Expandir/Recolher) |
| :---: |
| ![Grafo de Cobertura](screenshots/assets_test.png) |

| Gravação de Tráfego MITM | Chat Interativo (Human-in-the-Loop) |
| :---: | :---: |
| ![Tráfego](screenshots/traffic.png) | ![Chat](screenshots/chat.png) |

| Gestão de Agentes | Configuração de LLMs |
| :---: | :---: |
| ![Agentes](screenshots/agents.png) | ![LLM](screenshots/llm.png) |

| Aprovações de Interceptação | Logs do Backend |
| :---: | :---: |
| ![Interceptação](screenshots/intercept.png) | ![Logs](screenshots/logs.png) |

---

## Início Rápido

> **Requisitos básicos:** **PostgreSQL 15+** (ou Docker) e ao menos uma chave de API de LLM compatível (Anthropic, OpenAI, Gemini ou NVIDIA NIM), configurável por variável de ambiente ou pela interface web em **Configuração de LLM**.
>
> Para o passo a passo detalhado em bare-metal, configuração de firewall (UFW), Nginx com HTTPS/Let's Encrypt e checklist de endurecimento, consulte **[INSTALL-PTBR.md](INSTALL-PTBR.md)**.

### Opção 1: Docker Compose com Build Local do Fork (Recomendado)

Para executar este fork PT-BR com isolamento completo (`postgres` + `docker-socket-proxy` + `artex` + `artex-gateway` + contêineres `artex-sandbox` não-root):

```bash
# 1. Clone o repositório e entre no diretório do projeto
git clone <URL_DO_SEU_FORK> artex-ptbr
cd artex-ptbr

# 2. Compile o binário Linux embutido (ajuste para linux/arm64 em hosts ARM64)
ARTEX_OUTPUT=dist/amd64/artex ./build.sh --target linux/amd64

# 3. Construa a imagem Docker local do plano de controle
docker build -t artex-ptbr:local .

# 4. Prepare o .env com permissões restritas
cp .env.example .env
chmod 600 .env
```

Edite o `.env` para configurar:
- `ARTEX_IMAGE=artex-ptbr` e `ARTEX_TAG=local`
- `POSTGRES_PASSWORD` e `ARTEX_PG_APP_PASSWORD` (senhas fortes geradas com `openssl rand -hex 24`)
- `ARTEX_HOST_DATA_DIR` (caminho absoluto do diretório `./data` no host)
- `ARTEX_DOCKER_PROXY_TOKEN` e `ARTEX_GATEWAY_TOKEN` (tokens aleatórios via `openssl rand -hex 32`)
- `ARTEX_BACKUP_PASSPHRASE` (opcional, ≥12 caracteres para backups cifrados)

Suba a pilha:

```bash
docker compose up -d
# Acesse: http://127.0.0.1:8787 (na primeira visita, defina a senha de administrador em /setup)
```

> **Alternativa guiada:** O script `./install.sh` também automatiza o preenchimento de tokens, diretórios e senhas do `.env` para Docker ou compilação local.

### Opção 2: Bare-Metal (Binário Único com Frontend Embutido)

Requer **Go 1.26+**, **Node.js 20+** e **PostgreSQL** em execução local:

```bash
# Instalação guiada (cria role dedicada sem superuser, banco, .env 0600, compila ./artex e configura Nginx HTTPS)
sudo bash scripts/install-all.sh

# Carregue as variáveis e inicie via supervisor (necessário para reinício limpo em restauração/atualização)
set -a && source .env && set +a
./start.sh
```

Ou manualmente:

```bash
# 1. Compile o binário único (frontend estático + backend Go)
ARTEX_OUTPUT=./artex ./build.sh

# 2. Configure o banco em .env (ARTEX_PG_DSN) ou config.json (chmod 600)
cp .env.example .env && chmod 600 .env
# (edite ARTEX_PG_DSN apontando para a role dedicada do PostgreSQL)

# 3. Inicie o ARTEX (bind em loopback por padrão: http://127.0.0.1:8787)
set -a && source .env && set +a
./start.sh
```

### Opção 3: Modo Desenvolvimento (Hot-Reload)

Para desenvolver frontend e backend simultaneamente:

```bash
set -a && source .env && set +a
./dev.sh
# Backend Go: :8787 | Proxy de Tráfego: 127.0.0.1:8788 | Frontend Next.js: http://localhost:3000
```

### Proxy Reverso Nginx com HTTPS (Opcional)

O repositório inclui um template endurecido em [`nginx/artex.conf`](nginx/artex.conf) (TLS 1.2/1.3, cabeçalhos de segurança consistentes em todos os blocos, suporte a SSE sem bufferização e WebSockets):

```bash
sudo bash scripts/install-nginx.sh
# Acesse: https://localhost (certificado self-signed local; use certbot/Let's Encrypt em produção)
```

---

## Skills Incluídas (`skills/`)

O ARTEX carrega automaticamente todas as skills presentes no diretório `skills/` (visíveis e gerenciáveis em **Sistema → Skills**). Este fork inclui **13 skills completas e padronizadas em Português do Brasil**:

| Skill | Finalidade | Recursos adicionais |
|---|---|---|
| [`api-recon`](skills/api-recon/SKILL.md) | Reconhecimento completo de APIs web, rotas frontend, parâmetros e gatilhos de UI em SPAs/MPAs (Fases 0 a 5, análise estática + runtime + árvore de permissões) | [`reference.md`](skills/api-recon/reference.md) + templates em `scripts/` |
| [`bbot-recon`](skills/bbot-recon/SKILL.md) | Reconhecimento amplo de subdomínios, registros DNS, CNAMEs pendentes e superfície externa com BBOT / `subfinder` / `dnsx` / `httpx` | — |
| [`codeaudit`](skills/codeaudit/SKILL.md) | Auditoria estática de código-fonte (caixa branca), rastreamento *source-to-sink* e revisão de controle de acesso | — |
| [`iot-camera-recon`](skills/iot-camera-recon/SKILL.md) | Inventário e auditoria defensiva de câmeras IP e serviços RTSP, ONVIF e HTTP com taxa conservadora | — |
| [`nmap-recon`](skills/nmap-recon/SKILL.md) | Descoberta controlada de hosts, portas TCP/UDP, serviços, banners e versões com Nmap | — |
| [`nuclei-scan`](skills/nuclei-scan/SKILL.md) | Varredura direcionada de CVEs, exposições e configurações incorretas com Nuclei e validação manual obrigatória | — |
| [`patch-diff`](skills/patch-diff/SKILL.md) | Análise comparativa de patches de segurança, causa raiz, alcançabilidade e caça a variantes | — |
| [`playwright-cli`](skills/playwright-cli/SKILL.md) | Automação de navegador, snapshots, mock de rede, tracing, gravação e depuração via `playwright-cli` | 9 guias em `references/` |
| [`scopesentry`](skills/scopesentry/SKILL.md) | Operação da plataforma ScopeSentry via MCP (projetos, tarefas, templates, consulta/contagem de ativos e nós) | Desbloqueia `mcps: ScopeSentry` |
| [`secret-scan`](skills/secret-scan/SKILL.md) | Detecção de segredos, chaves de API, tokens e credenciais expostas com Gitleaks e TruffleHog | — |
| [`sqli-testing`](skills/sqli-testing/SKILL.md) | Detecção e validação controlada e não destrutiva de injeção de SQL com SQLMap | — |
| [`web-auth-testing`](skills/web-auth-testing/SKILL.md) | Auditoria de autenticação, cookies de sessão, tokens JWT e controle de acesso (IDOR/BOLA/BFLA) | — |
| [`web-fuzzing`](skills/web-fuzzing/SKILL.md) | Descoberta calibrada de diretórios, rotas ocultas, arquivos e parâmetros HTTP com `ffuf`/`feroxbuster` | — |

---

## Servidores MCP (Model Context Protocol)

O ARTEX suporta integração MCP nos dois sentidos:

1. **Servidores MCP externos usados pelos agentes do ARTEX**: gerenciados em **Sistema → MCP** (suporte a `stdio`, `http` Streamable HTTP e `sse`). Consulte o guia completo com recomendações e boas práticas em **[`docs/MCPS-PTBR.md`](docs/MCPS-PTBR.md)**.
2. **Servidor MCP nativo exposto pelo ARTEX (`/mcp`)**: permite que agentes externos inspecionem tarefas/achados e controlem execuções usando tokens Bearer com escopos granulares (`read`, `task:create`, `task:control`), restrição por empresa, allowlist de IP de origem e trilha de auditoria. Desabilitado por padrão em **Configurações do Sistema → Servidor MCP**.

---

## Arquitetura Geral

O ARTEX adota uma **Arquitetura de Grafo Duplo (*Dual-Graph*)** que separa o inventário persistente de ativos da cadeia de raciocínio de cada tarefa, orquestrada por um loop orientado a eventos:

```mermaid
flowchart TB
  subgraph FE["Frontend Next.js (embutido via go:embed)"]
    UI["Painel · Tarefas · Ativos · Grafo de Cobertura · Tráfego · Chat · Configurações"]
  end
  subgraph SRV["Backend Go (net/http)"]
    API["REST /api/* · Cookie HttpOnly + CSRF · SSE"]
    ENG["Engine (plannerLoop + N workers)"]
    MGR["Manager (ciclo de vida de tarefas e armazenamento)"]
  end
  subgraph AG["Agentes (norma SDK)"]
    GO["goals (decomposição e escopo)"]
    PL["planner (orquestração de intents + todolist)"]
    WK["worker (execução ×N)"]
    MA["mainagent (chat human-in-the-loop)"]
    RT["retester / reporter (reteste e deduplicação IA)"]
  end
  subgraph DB["PostgreSQL"]
    AGRAPH["Asset Graph (empresas, domínios, IPs, serviços, endpoints)"]
    EGRAPH["Exploration Graph (goals, intents, facts, findings, anchors)"]
  end
  subgraph SUB["Subsistemas de Segurança e Tráfego"]
    PROXY["Proxy MITM + Gateway Transparente (DNS pinning + verificação TLS)"]
    GUARD["toolguard / intercept (aprovação humana + scrubbing de env)"]
    EXT["MCP · 13 Skills · Backups AES-256-GCM · Relatórios"]
  end

  UI -->|HTTPS / HTTP| API
  API --> MGR --> ENG
  ENG --> PL
  ENG --> WK
  API --> MA
  API --> GO
  ENG --> RT
  PL --> DB
  WK --> DB
  MA --> DB
  GO --> DB
  WK --> PROXY
  WK --> GUARD
  PL -.-> EXT
  WK -.-> EXT
  MA -.-> EXT
```

### Recursos Principais da Plataforma

- **Grafo de Ativos + Grafo de Exploração**: deduplicação determinística de ativos (`domínio → subdomínio → serviço → endpoint`), cobertura visual por ativo e troca de rastros entre workers (`search_all_worker_traces`).
- **Deduplicação de Vulnerabilidades por IA e Reteste Isolado**: agrupamento automático de achados pela causa raiz sem sobrescrever evidências originais, e sessões isoladas de reteste (`retester`) com vereditos estruturados.
- **Sincronização de Ativos (ScopeSentry)**: importação direta de domínios, subdomínios, IPs, portas e endpoints por projeto ou tarefa.
- **Gravação Completa de Tráfego e Interceptação**: proxy MITM integrado, gateway transparente para sandboxes Docker, regras de aprovação/bloqueio de ferramentas e *Request Repeater*.
- **Backup e Migração em Um Clique**: exportação/restauração atômica de PostgreSQL, workspaces, certificados CA e skills — com criptografia autenticada opcional via `ARTEX_BACKUP_PASSPHRASE`.

---

## Principais Variáveis de Ambiente

Consulte [`.env.example`](.env.example) para a lista comentada completa:

| Variável | Descrição |
|---|---|
| `ARTEX_PG_DSN` | String de conexão PostgreSQL em modo bare-metal (use role dedicada sem superuser) |
| `ARTEX_BIND_ADDR` | Endereço de bind do servidor (padrão seguro: `127.0.0.1`) |
| `ARTEX_BACKUP_PASSPHRASE` | Frase-senha (≥12 caracteres) para cifrar backups com AES-256-GCM + PBKDF2 |
| `ARTEX_UPDATE_REPO` | Repositório `owner/repo` do fork para atualizações online (vazio = desabilitado/*fail-closed*) |
| `ARTEX_SANDBOX_MODE` | Modo de execução do sandbox: `docker` (recomendado) ou `local` |
| `ARTEX_SANDBOX_ALLOW_NET_RAW` | Mantém `CAP_NET_RAW` desligado por padrão (`false`) nos contêineres sandbox |
| `ARTEX_PROXY_BLOCK_PRIVATE` | Se `true`, bloqueia também faixas privadas RFC1918 no proxy (além de loopback e metadados de nuvem, sempre bloqueados) |
| `ANTHROPIC_API_KEY` / `OPENAI_API_KEY` / `GEMINI_API_KEY` / `NVIDIA_API_KEY` | Chaves opcionais de provedores LLM (também configuráveis pela interface web) |
| `ARTEX_HTTP_USER_AGENT` | Sobrescreve o *User-Agent* HTTP padrão (vazio = rotação aleatória; veja [`HTTP_USER_AGENT.md`](HTTP_USER_AGENT.md)) |

---

## Aviso Legal e Uso Autorizado

> **⚠️ Leia antes de usar:** Este software destina-se exclusivamente a **pesquisa defensiva, estudo em laboratório isolado e avaliações de segurança devidamente autorizadas** (com escopo explícito e permissão formal por escrito do proprietário dos sistemas, incluindo programas oficiais de Bug Bounty e VDP dentro das regras estabelecidas).

- **É estritamente proibido** utilizar o ARTEX contra sistemas, redes ou aplicações sem autorização prévia e documentada.
- Não insira segredos de produção, dados pessoais sensíveis ou credenciais de terceiros sem as devidas salvaguardas contratuais e técnicas.
- O usuário assume **responsabilidade exclusiva** pela conformidade com todas as leis aplicáveis (incluindo LGPD e legislação de crimes cibernéticos de sua jurisdição).
- O projeto é fornecido **"NO ESTADO EM QUE SE ENCONTRA" (*AS IS*)**, sem garantias de qualquer natureza.

---

## Licença e Créditos

Este projeto é distribuído sob a licença **[GNU Affero General Public License v3.0 (AGPL-3.0)](LICENSE)**.

- Você pode usar, estudar, modificar e redistribuir este software livremente, desde que **obras derivadas também sejam disponibilizadas sob AGPL-3.0** — inclusive quando o software modificado for operado como serviço acessível pela rede (obrigação de disponibilizar o código-fonte correspondente).
- **Créditos ao projeto original:**
  - Upstream direto: **[RuoJi6/ARTEX](https://github.com/RuoJi6/ARTEX)** (`v0.3.41`), mantido por [ChainReactors](https://www.chainreactors.ai)
  - Projeto base e SDK de agentes: **[Autumn-27/ARTEX](https://github.com/Autumn-27/ARTEX)** e **[Autumn-27/norma](https://github.com/Autumn-27/norma)**
  - Referência arquitetural: [oritera/Cairn](https://github.com/oritera/Cairn)
