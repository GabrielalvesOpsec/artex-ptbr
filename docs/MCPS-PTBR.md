# Guia de Servidores MCP para o ARTEX (PT-BR)

Este guia reúne boas práticas e recomendações de servidores **MCP (Model Context Protocol)** para estender as capacidades dos agentes do ARTEX, além de explicar a diferença entre **consumir** servidores MCP externos e **expor** o servidor MCP nativo do próprio ARTEX.

---

## 1. Dois Modos de Integração MCP no ARTEX

É importante distinguir os dois menus da interface:

| Direção | Onde configurar na UI | Finalidade |
|---|---|---|
| **ARTEX como cliente MCP** | **Sistema → MCP** (`/system/mcp`) | Conecta servidores MCP externos (ferramentas de documentação, análise estática, proxy, inventário de ativos etc.) para que os **agentes do ARTEX** os chamem. |
| **ARTEX como servidor MCP** | **Sistema → Configurações → Servidor MCP** (`/system/settings`) | Expõe o endpoint `POST /mcp` (Streamable HTTP) do próprio ARTEX para que **agentes externos** consultem tarefas/achados e gerenciem execuções com tokens Bearer escopados. |

---

## 2. Como Adicionar um Servidor MCP Externo no ARTEX

1. Acesse **Sistema → MCP** (`/system/mcp`).
2. Clique em **Adicionar servidor MCP** (*Add MCP Server*).
3. Preencha os campos conforme o transporte utilizado:
   - **Nome (`Name`)**: identificador único do servidor (ex.: `context7`, `semgrep`, `ScopeSentry`).
     > **Atenção:** os nomes reservados **`browser`** (Playwright integrado) e **`ScopeSentry`** (sincronização de ativos e skill `scopesentry`) são referenciados diretamente pelo backend — não os renomeie.
   - **Transporte (`Transport`)**: `stdio`, `http` (Streamable HTTP) ou `sse` (SSE legado).
   - **Comando (`Command`)** e **Argumentos (`Args`)** *(para `stdio`)*: executável e array JSON de argumentos (ex.: comando `npx`, args `["-y", "@upstash/context7-mcp"]`).
   - **URL** *(para `http` / `sse`)*: endereço completo do endpoint MCP (ex.: `http://127.0.0.1:8082/mcp` ou `http://127.0.0.1:9876/sse`).
   - **Variáveis / Cabeçalhos (`Env`)**: objeto JSON com variáveis de ambiente (no modo `stdio`) ou cabeçalhos HTTP como `{"Authorization": "Bearer ..."}` / `{"X-API-Key": "..."}` (nos modos `http`/`sse`).
   - **Habilitado (`Enabled`)**: marque para ativar o servidor.
   - **Inseguro (`Insecure`)**: mantenha **desmarcado** por padrão; marque apenas em redes locais isoladas quando um servidor interno utilizar certificado TLS autossinado.
4. Salve e vincule a visibilidade do MCP aos agentes desejados em **Sistema → Agentes** (ou associe-o ao campo `mcps:` de uma skill em **Sistema → Skills** para carregamento sob demanda).

---

## 3. Servidores MCP Integrados ao ARTEX

| Nome | Transporte | Observações |
|---|---|---|
| `browser` | `stdio` (`@playwright/mcp`) | Semeado automaticamente para navegação headless e capturas de tela de reprodução; o ARTEX gerencia o proxy de gravação e a CA automaticamente. |
| `ScopeSentry` | `http` | Semeado desabilitado por padrão; configure URL + `X-API-Key` para sincronização de ativos (`/function/sync`) e uso com a skill [`scopesentry`](../skills/scopesentry/SKILL.md). |

---

## 4. MCPs Gerais e de AppSec Recomendados

Exemplos de servidores MCP amplamente utilizados em fluxos de auditoria, desenvolvimento seguro e reconhecimento autorizado (ajuste comandos/portas conforme o seu ambiente):

| Servidor MCP | Categoria | Transporte | Exemplo de comando / endpoint | Para que serve |
|---|---|---|---|---|
| **Context7** | Documentação técnica | `stdio` | `npx -y @upstash/context7-mcp` | Consulta documentação atualizada de frameworks, SDKs e bibliotecas durante revisões de código (`codeaudit`) e análise de patches (`patch-diff`). |
| **Memory** | Memória estruturada | `stdio` | `npx -y @modelcontextprotocol/server-memory` | Grafo de conhecimento local persistente para manter contexto, hipóteses e correlações entre sessões de auditoria. |
| **Fetch** | Consulta HTTP controlada | `stdio` | `uvx mcp-server-fetch` | Busca e conversão limpa de páginas web/documentação técnica para Markdown (use sempre dentro da política de escopo). |
| **Semgrep MCP** | Análise estática (SAST) | `stdio` | `uvx semgrep-mcp` | Execução estruturada de regras Semgrep em repositórios locais para complementar `codeaudit` e caça a variantes em `patch-diff`. |
| **ScopeSentry** | Gestão de superfície (ASM) | `http` | `http://<host>:8082/mcp` (`X-API-Key`) | Consulta projetos, tarefas, templates, nós e ativos descobertos (veja `skills/scopesentry/SKILL.md`). |
| **Burp Suite MCP** | Proxy / Testes Web | `sse` | `http://127.0.0.1:9876/sse` *(ou `host.docker.internal` no Docker)* | Integração com histórico de proxy, Repeater e inspeção HTTP do Burp Suite. |
| **Caido MCP** | Proxy / Testes Web | `stdio` / `http` | Conforme bridge instalada (ex.: `caido-mcp`) | Integração com requisições, filtros HTTPQL e achados gerenciados no Caido. |
| **Ghidra MCP** | Engenharia reversa | `stdio` | `ghidra-mcp` | Consulta funções descompiladas, símbolos e referências cruzadas em binários abertos no Ghidra. |
| **Radare2 MCP** | Engenharia reversa | `stdio` | `r2mcp` | Análise estática de binários e firmware via radare2. |
| **IDA Pro / Binary Ninja MCP** | Engenharia reversa | `stdio` | `ida-pro-mcp` / `binaryninja-mcp` | Ponte para análise de binários no IDA Pro ou Binary Ninja. |
| **Frida MCP** | Instrumentação dinâmica | `stdio` | `frida-mcp` | Apoio a inspeção dinâmica em laboratório autorizado (mobile/desktop). |

> **Dica para implantações Docker:** quando um servidor MCP estiver rodando na máquina host (como Burp Suite ou Caido), `127.0.0.1` dentro do contêiner aponta para o próprio contêiner. Utilize o endereço alcançável do host (por exemplo, `host.docker.internal`) e garanta que o serviço escute apenas na interface da ponte Docker, nunca em toda a rede pública.

---

## 5. Projetos Comunitários para Orquestrar o ARTEX via MCP

Além do endpoint nativo `/mcp` embutido no ARTEX, a comunidade mantém integrações e coleções úteis:

| Projeto | Transporte / Stack | Descrição |
|---|---|---|
| [`brasalabs6/artex-mcp`](https://github.com/brasalabs6/artex-mcp) | Streamable HTTP (Go stdlib) | Expõe a API HTTP do ARTEX como 17 ferramentas MCP externas sem precisar modificar o binário do ARTEX. |
| [`Dhl26/artex-mcp-server`](https://github.com/Dhl26/artex-mcp-server) | `stdio` / `streamable-http` / `sse` (Python, AGPL-3.0) | Integração para ciclo de vida de tarefas, achados, relatórios, grafo de ativos e tráfego MITM. |
| [`JoasASantos/artex-arsenal-kit`](https://github.com/JoasASantos/artex-arsenal-kit) | Coleção comunitária | Conjunto de skills, presets de MCP e ferramentas customizadas voltadas ao ecossistema ARTEX. |

---

## 6. Endpoint MCP Nativo do ARTEX (`/mcp`)

Quando habilitado em **Sistema → Configurações → Servidor MCP**:

- **URL:** `https://<seu-host-artex>/mcp` (ou `http://127.0.0.1:8787/mcp` em acesso local)
- **Transporte:** Streamable HTTP (`application/json`)
- **Autenticação:** `Authorization: Bearer artex_mcp_...` (tokens exibidos uma única vez, com suporte a expiração e revogação imediata)
- **Escopos disponíveis:**
  - `read`: `list_tasks`, `get_task`, `get_task_graph`, `list_task_findings`, `list_companies`, `list_task_categories`, `list_llm_profiles` (sem expor chaves de API)
  - `task:create`: `spawn_task` (limitável por empresa, tarefas ativas simultâneas e cota por hora)
  - `task:control`: `pause_task`, `resume_task`, `add_task_hint`

Capacidades **nunca expostas** pelo `/mcp`: criação/edição de ferramentas customizadas, servidores MCP ou skills; leitura/escrita arbitrária no workspace; chaves de LLM e configurações do sistema.

---

## 7. Boas Práticas de Segurança com MCPs

- **Nunca exponha `/mcp` nem servidores MCP auxiliares diretamente à internet.** Restrinja a `127.0.0.1`, VPN privada ou configure **Lista de Permissão de Origem (*Source Allowlist*)** + **Proxies Confiáveis (*Trusted Proxies*)** no ARTEX.
- **Princípio do menor privilégio:** conceda escopos mínimos aos tokens (`read` por padrão; só habilite `task:create` com limite de empresa e cotas rígidas).
- **Trate saídas de MCP como entrada não confiável:** respostas vindas de alvos externos, banners ou páginas HTML podem conter tentativas de *prompt injection*.
- **Isolamento de credenciais:** utilize o mecanismo `Env` da configuração do MCP (nunca grave chaves de API em arquivos versionados ou prompts).
- **Validação TLS:** evite ativar a opção `Insecure` fora de redes locais de laboratório.
