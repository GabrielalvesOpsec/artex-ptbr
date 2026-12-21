---
name: api-recon
description: Reconhecimento completo de APIs web, rotas frontend, parâmetros e gatilhos de interface em aplicações autorizadas. Invoque ao mapear endpoints de sites SPA ou MPA.
---

# API Recon (Reconhecimento de Interfaces Frontend)

Sob **autorização explícita**, descubra com a máxima abrangência possível: **APIs de backend** (caminhos, métodos, parâmetros, corpos de resposta), **rotas de frontend** e **pontos de disparo de funcionalidades na UI** (abas, modais, ações em tabelas etc.).

---

## Limites e Proibições (Leitura Obrigatória — Violar Caracteriza Extrapolação)

Esta skill executa **exclusivamente reconhecimento de superfície de APIs e parâmetros**; não é fase de caça a vulnerabilidades nem de exploração/pentest ativo.

### Limites da Tarefa

| Escopo | Permitido | Proibido |
|---|---|---|
| **Objetivo** | Enumerar `path`, `method`, parâmetros, rotas e gatilhos de UI | Explorar SQLi/XSS/IDOR/força bruta/fuzzing de vulnerabilidades, adulteração de requisições para ataque ou operações destrutivas |
| **Autenticação** | Hook + stub/mock para contornar portões de login **no cliente** | Solicitar ou adivinhar usuário/senha; tentar submissão real de formulários de login |
| **Runtime** | Hook de endpoints sem credenciais, usando respostas mock para fazer a SPA entrar no shell autenticado | Fluxos que dependam de sessão real de backend para prosseguir |

### Análise Dinâmica Sem Credenciais (Padrão na Fase 3)

1. Por meio de `preload.js` / `runtime_harvest.js`, **intercepte e faça stub** dos endpoints de bootstrap (login, permissões, menus);
2. Para endpoints de consulta de negócio, retorne um corpo mock com **estrutura válida, código de negócio bem-sucedido e dados que podem estar vazios**;
3. Permita que o frontend renderize as páginas autenticadas mesmo sem backend ou diante de respostas `401`, disparando mais requisições XHR/fetch/WebSocket;
4. **Dados vazios, tabelas em branco e placeholders de UI são comportamentos esperados** — não mude para login real nem para testes de vulnerabilidade por causa disso.

**Em resumo**: use mocks para expandir as rotas e a montagem de componentes do frontend e **grave apenas as requisições de saída (outbound)**; o que o backend devolve não importa — o que importa é **quais outros endpoints o frontend passa a chamar**.

### Proibições Rígidas de Fluxo

| Proibido | Alternativa obrigatória |
|---|---|
| Usar `grep`/`curl`/`Read` no bundle principal `index-*.js` antes de concluir a Fase 1 para extrair paths de API | Executar `OUTDIR/harvest_static.py` |
| Escrever scripts avulsos como `extract_apis.py` para substituir o harvest | Ajustar `OUTDIR/harvest_static.py` e reexecutar |
| Repetir o mesmo `grep`/comando que já falhou ≥2 vezes | Mudar de estratégia: ler logs de ferramenta, ajustar o harvest ou consultar `reference.md` |
| Pular Gate A/B e executar diretamente os scripts originais em `scripts/` | Copiar para `OUTDIR` e adaptar ao alvo |
| Autenticação real com usuário/senha, OTP ou OAuth | Usar stub/mock (conforme acima) |
| Pular stubs sob pretexto de "obter dados reais" para testar quebra de controle de acesso ou injeção | Gravar apenas requisições outbound dentro do limite de reconhecimento |
| Exclusões, exportação de dados sensíveis, escrita em lote ou ações irreversíveis | Aplica-se também aos cliques do modo `coverage` |
| Afirmar que todas as páginas e APIs foram mapeadas sem concluir runtime + enumeração dinâmica | Cumprir a "Definição de Conclusão" ou documentar limitações |
| Afirmar que todos os parâmetros foram mapeados sem concluir a matriz de disparo + diff | Executar matriz da Fase 3b + diff da Fase 5 |
| Inferir obrigatoriedade/opcionalidade a partir de uma única amostra de runtime | Usar diff de múltiplas amostras, regras de validação ou inferência por erro |

---

## Modelo em Duas Camadas e Modos de Execução

| Camada | Artefatos gerados | Limite natural |
|---|---|---|
| **Estática** (bundles JS) | Lista ampla de paths de endpoints, rascunho de rotas, candidatos a campos de payload | Sem método HTTP; parâmetros exigem Fase 1b; pode perder URLs montadas dinamicamente em runtime |
| **Runtime** (sessão viva) | Método + body + resposta + URLs dinâmicas + WS/SSE; diff de múltiplas amostras completa parâmetros | A página precisa ser renderizada para disparar a chamada; uma única amostra não define obrigatoriedade |

| Modo de execução | Motor | Quando usar |
|---|---|---|
| **depth** | `runtime_harvest.js` (Puppeteer) | Inventário de APIs, `METHOD`/parâmetros/respostas, WS/SSE, execução em lote reproduzível |
| **coverage** | Navegador + `preload.js` | Clicar em abas, modais e tabelas para cobertura mais profunda de funcionalidades |
| **both** | Primeiro `depth`, depois `coverage` | Cobertura mais completa, porém mais demorada |

**Metodologia de parâmetros** (não existe script universal): para paths use harvest/regex; para parâmetros use **expansão de janela por âncora + cadeia de binding de UI + diff de múltiplas amostras + inferência por erros** (receitas de `grep` na Seção J de [reference.md](reference.md)).

---

## Definição de Conclusão

Somente declare o reconhecimento concluído quando todos os critérios abaixo forem atendidos:

- [ ] **Estática**: Fase 1 concluída com `api_static.txt`, `routes.txt` e `js/`
- [ ] **Runtime**: pelo menos `depth` ou `coverage` executado; em `coverage`/`both`, **hooks ativos + ciclo de enumeração dinâmica** concluídos
- [ ] **Entrada no shell**: navegação para rotas de negócio sem redirecionar para `/login` (atentar a rotas com hash `#`)
- [ ] **Parâmetros**: em `coverage`/`both`, matriz de disparo de parâmetros + `param_samples.json` concluídos; Fase 5 gera `params_merged.json`
- [ ] **Profundidade** (se páginas de módulo ficarem em branco): Fase 4 de reconstrução da árvore de permissões executada e Fase 3 reexecutada até surgirem **APIs de módulo** (não apenas locale/bootstrap)
- [ ] **Entrega**: todos os artefatos da Fase 5 completos (ver tabela de entregas); ativos de serviços e endpoints gravados via `insert_assets`

---

## Scripts e Gates de Controle

Os arquivos em `scripts/` são apenas templates de referência; é **proibido** executá-los sem adaptação e tratá-los como resultado final.

**Regra**: ler primeiro → adaptar ao alvo → gravar em `OUTDIR` (ex.: `recon/`) → registrar alterações em `CHANGES.md`; se a arquitetura do alvo divergir, reescrever seguindo a metodologia aproveitando apenas a estrutura.

| Gate | Quando | Script de referência → cópia em `OUTDIR` | Ajustes mais comuns |
|---|---|---|---|
| **Gate A (Estática)** | Após a Fase 0 e antes da **primeira** execução de harvest/spider | `harvest_static.py` / `spider_mpa.py` | **Na maioria dos sites a regex padrão já funciona**; altere apenas quando o manifest/dialeto divergir (regex de endpoint, `publicPath` webpack/Vite, `--exclude`/cookie em MPA) |
| **Gate B (Runtime)** | Após a Fase 2 e antes de rodar `depth`/`coverage` | `runtime_harvest.js` / `preload.js` + `config.json` | Chaves de Cookie/`localStorage`, valor de sucesso em `neutralize`, `stubs`, regex de login, prefixo de API, hash/history |

**Ordem obrigatória para SPA** (não inverter; a numeração das fases tem precedência sobre "explorar antes de rodar script"):

| Etapa | Obrigatório | Proibido |
|---|---|---|
| Ao concluir a Fase 0 | Próximo comando Bash = `python3 OUTDIR/harvest_static.py <URL> OUTDIR` | Usar `curl`/`grep`/`Read` no entry principal `index-*.js` (frequentemente >500 KB) |
| Gate A | Copiar script → pequenos ajustes se necessário → **executar imediatamente** | Extrair APIs manualmente antes de decidir rodar o harvest |
| Antes de concluir a Fase 1 | Validar saída com `wc -l`; se houver 404, ajustar o harvest e tentar novamente | Escrever scripts manuais de extração; repetir `grep` em URLs não baixadas |
| A partir da Fase 1b | Executar `grep` apenas em `OUTDIR/js/*.js` | Usar o bundle principal no lugar do harvest |

- ✅ Copiar `harvest_static.py` → (opcional) ajustar regex → **executar imediatamente**
- ❌ Baixar bundle principal com `curl` → vários `grep` → script temporário de extração → só depois rodar harvest
- **MPA**: após a Fase 0, próximo comando Bash = `python3 OUTDIR/spider_mpa.py ...`

---

## Restrições de Ferramentas e Saída

| Restrição | Regra |
|---|---|
| Arquivos grandes | **Proibido** ler (`Read`) ou enviar para o contexto `grep` bruto em `index-*.js` >100 KB; processe em lote via scripts em `OUTDIR` |
| Saída de `grep` | Sempre usar `\| head -20` ou `-m 5`; mantenha na conversa apenas resumo de paths, sem colar trechos extensos de bundle |
| Validação | Usar `wc -l` e `ls \| wc -l`; não ler diretórios inteiros para o contexto |
| Teste inicial de regex | Opcional, ≤1 vez, apenas em chunks pequenos (≤50 KB) ou HTML; a referência estática oficial é sempre o harvest |
| Referência | Receitas, templates e solução de problemas ficam em [reference.md](reference.md); não duplique seu conteúdo inline |

---

## Roteiro de Execução

```
Fase 0 Classificação + OUTDIR
  → Gate A → Fase 1 harvest (★ EXECUTAR IMEDIATAMENTE ★)
  → Fase 1b Engenharia reversa de parâmetros
  → Fase 2 Três portões de autenticação → config.json
  → Gate B → Fase 3 Runtime + matriz de parâmetros
  → Fase 4 Árvore de permissões (quando necessário) → reexecutar Fase 3
  → Fase 5 Consolidação e relatório + insert_assets em lote para todos os serviços e endpoints descobertos (sem omitir nenhum ativo descoberto)
```

Siga na ordem; **não avance para a fase seguinte antes de concluir a anterior**.

1. [ ] **Fase 0**: classificar SPA/MPA; criar `OUTDIR` → [Fase 0](#fase-0--classificação)
2. [ ] **Gate A + Fase 1**: copiar script → executar harvest **imediatamente** → validar com `wc -l` → [Fase 1](#fase-1--estática)
3. [ ] **Fase 1b**: expansão de janela por âncora + camada de binding → `param_candidates.json` → [Fase 1b](#fase-1b--engenharia-reversa-de-parâmetros)
4. [ ] **Fase 2**: mapear os três portões de autenticação → `config.json` → [Fase 2](#fase-2--os-três-portões-de-autenticação)
5. [ ] **Gate B**: adaptar scripts de runtime → [Fase 3](#fase-3--runtime)
6. [ ] **Fase 3**: executar `depth` / `coverage` / `both`; confirmar entrada no shell; executar matriz de disparo de parâmetros → `param_samples.json`
7. [ ] **Fase 4** (se necessário): reconstruir árvore de permissões → atualizar stubs → reexecutar Fase 3 → [Fase 4](#fase-4--reconstrução-da-árvore-de-permissões)
8. [ ] **Fase 5**: consolidar entregas + relatório + `insert_assets` → [Fase 5](#fase-5--consolidação-e-relatório)

---

## Fase 0 — Classificação

Baixe o HTML inicial e **crie `OUTDIR`** (nunca altere os arquivos originais em `scripts/`):

- **SPA**: HTML enxuto + `<div id="app">` + chunks JS → Fases 1 a 5
- **MPA**: renderização no servidor (SSR) + `<form>`, sem bundle de endpoints → após Gate A:

```bash
python3 recon/spider_mpa.py <BASE_URL> <OUTDIR> [--cookie "session=..."] [--max 300] [--depth 5] [--exclude "logout|delete|destroy"]
```

Produz `forms.txt`, `links.txt` e `api_inline.txt`. Se `forms.txt` vier praticamente vazio em um site SPA → siga para a Fase 1.

---

## Fase 1 — Estática

Cumpra [Scripts e Gates de Controle](#scripts-e-gates-de-controle) e [Restrições de Ferramentas e Saída](#restrições-de-ferramentas-e-saída).

```bash
python3 recon/harvest_static.py <BASE_URL> <OUTDIR>
```

O harvest analisa as tags `<script>` do HTML → lê o manifest webpack/Vite → baixa todos os lazy chunks → gera `js/`, `api_static.txt`, `routes.txt` e `chunkmap.txt`.

```bash
wc -l OUTDIR/api_static.txt OUTDIR/routes.txt
ls OUTDIR/js | wc -l
```

- Compare a contagem de chunks baixados com o manifest: em caso de `404`, ajuste o harvest e reexecute (não faça `curl` manual chunk por chunk).
- Se `api_static.txt` retornar poucos resultados → afrouxe a regex de endpoints na cópia em `OUTDIR` e reexecute (ver Seção E em [reference.md](reference.md)).

### Fase 1b — Engenharia Reversa de Parâmetros

Os paths vêm da Fase 1; os campos de parâmetros exigem etapa dedicada. Respeite [Restrições de Ferramentas e Saída](#restrições-de-ferramentas-e-saída).

**Critério de conclusão**: para os endpoints relevantes, ser capaz de informar nome do campo, local de transporte, tipo inferido, obrigatoriedade, valor de amostra e nível de confiança.

#### 1b.0 — Formato de Transporte

| Formato | Onde ficam os parâmetros | Onde buscar na análise estática |
|---|---|---|
| REST JSON | `body` + `query` | Perto do path âncora: `(params\|data\|body)\s*:\s*\{` |
| GraphQL | `variables` | Templates `gql`, declarações como `$page: Int` |
| Form tradicional | `urlencoded` | `<form>`, `FormData` |
| Upload de arquivo | `multipart` | `FormData.append` |
| Parâmetro de rota | `/user/:id` | Tabela de rotas + `useParams` / `$route.params` |
| Cifrado/Assinado | Encapsulado em `sign`/`data` | Hook na entrada da função de cifra (Seção D de `reference.md`) |

Saída: rotular cada endpoint com `transport: query|json|form|graphql|encrypted`.

#### 1b.1 — Expansão de Janela por Âncora

Use paths conhecidos da Fase 1 como âncora e expanda a janela para localizar o objeto montado:

```bash
grep -n '"/api/user/list"' OUTDIR/js/*.js | head -20
grep -rhoaE '.{0,120}("/api[^"]+").{0,200}' OUTDIR/js/*.js | head -20
grep -rhoaE '(params|data|body|payload)\s*:\s*\{' OUTDIR/js/*.js | head -20
```

| Camada de wrapper | Pistas de parâmetros |
|---|---|
| Instância Axios | `data` / `params` |
| Wrapper unificado `request` | Interceptador injeta campos globais |
| Cliente OpenAPI gerado | Assinatura gerada de métodos |
| React Query / SWR | Segundo argumento do hook |
| Vue composable | Parâmetros de entrada do composable |

Resíduos de tipagem/esquema: `yup`/`zod`/rules, `Form.Item name=`, Swagger embutido.

→ Gere `param_candidates.json`: `{ path, fields[], source: "static-callsite", confidence }`

#### 1b.2 — Camada de Binding

```
Campo de formulário → onFinish/handleSubmit → transform → payload da API
```

| Origem do binding | Técnica |
|---|---|
| Submit de formulário | Rastrear `submit` → `transform` → chamada de API |
| Busca em tabela | `getFieldsValue()` → `params` |
| Rota | `:id` / `?tab=` |
| Interceptador | `tenantId` global, paginação, `sign` |
| Select/enumeração | `options` → valores enumerados aceitos pela API |

No DevTools, acompanhe a call stack (Initiator) subindo de `fetch`/`XHR.send` até a função montadora do payload.

#### 1b.3 — Três Perguntas de Montagem (≠ Três Portões da Fase 2)

| Pergunta | O que responder |
|---|---|
| **Montagem** | Onde o payload é construído e quais transformações sofre |
| **Validação** | `required`, `pattern`, `enum` |
| **Transporte** | `path` / `query` / `body` / `multipart` / cabeçalhos |

Ao analisar o portão de interceptador (Fase 2), aproveite para identificar campos injetados globalmente (`Authorization`, `X-Tenant-Id`, `sign`).

#### 1b.4 — Integração com a Fase 3

Os campos candidatos vêm da análise estática e da camada de binding; **obrigatoriedade, opcionalidade e dependências condicionais** devem ser confirmadas via matriz de parâmetros da Fase 3 + diff + inferência por erros na Fase 5.

---

## Fase 2 — Os Três Portões de Autenticação

Faça `grep` em `OUTDIR/js/` (sempre com `head`) e registre os achados em `config.json` (receitas na Seção A de [reference.md](reference.md)):

| Portão | Pergunta | Palavras-chave |
|---|---|---|
| **Portão de renderização** | Como a aplicação decide que está autenticada? | `isLogin`, `getToken`, Cookie/`localStorage` |
| **Portão de interceptador** | O que dispara o redirecionamento para `/login`? | `response_code`, `errno`, interceptor do Axios |
| **Portão de conteúdo** | De onde vêm menus e permissões? | `menu`, `permission`, `role`, `acl`, `routes` |

Não confunda nomes de chaves do `localStorage` com credenciais — confirme sempre pela leitura no chunk ou na cadeia de requisições.

**Saída = Gate B**: consolide as conclusões em `config.json` e ajuste `OUTDIR/runtime_harvest.js` / `preload.js`.

### Fase 2b — Observação de APIs (Opcional)

Use o `preload.js` em `OUTDIR` para confirmar nomes de chaves de sessão, cabeçalhos `Authorization` e URLs aninhadas em respostas:

| Opção | Artefato/efeito |
|---|---|
| `recordDetail: true` | `__API_RECON_DETAIL__` |
| `observe.xhrHeaders: true` | Observação de cabeçalhos XHR |
| `extractUrlsFromResponse: true` | Extração de sub-APIs no corpo JSON |
| `observe.storageReads/cookieReads: true` | Retroalimentação do `config.json` |
| `neutralizeVueRouter: true` | `__API_RECON_ROUTES__` |

Ao final de cada rodada em `coverage`, exporte: `__API_RECON_LOG__`, `__API_RECON_DETAIL__`, `__API_RECON_ROUTES__` e `__API_RECON_OBSERVE__`.

---

## Fase 3 — Runtime

Exige Gate B concluído; cumpra [Limites e Proibições](#limites-e-proibições-leitura-obrigatória--violar-caracteriza-extrapolação) e a estratégia de mock sem credenciais.

Defina em `config.json`: `"runtimeMode": "depth" | "coverage" | "both"` (template na Seção B de [reference.md](reference.md)).

### Hooks e Stubs (Compartilhados entre `depth` e `coverage`)

| Camada | Escopo | Finalidade |
|---|---|---|
| L1 Preciso | Stubs de auth/permissões/bootstrap | Superar a checagem inicial da tela |
| L2 Correção negativa | Todas as respostas JSON | Converter códigos de não autenticado em sucesso |
| L3 Fallback | Chamadas `/api` não cobertas por L1 | Corpo de sucesso vazio para sustentar a renderização da UI |

- **depth**: autenticação fictícia + `forward` reescrevendo código de negócio + `stubs`; percorre `routes` (hash/history) e gera `runtime_api.json`
- **coverage**: injetar `preload.js` em **document-start** (CDP `addScriptToEvaluateOnNewDocument` ou Userscript)

Verificação: `window.__API_RECON_PRELOAD__` deve existir e rotas de negócio não podem redirecionar para `/login`.

```bash
cd recon && npm install
node runtime_harvest.js config.json
```

### 3b — Enumeração Dinâmica no Modo `coverage` (Obrigatória)

1. Navegação principal/barra lateral — clicar em cada item e aguardar tráfego de rede por 1–3 s
2. Abas — `role=tab`, `.ant-tabs-tab`
3. Tabelas — visualizar/editar/detalhar a primeira linha
4. Barras de ferramentas — exportar, filtrar, criar (**evitar exclusões irreversíveis**)
5. A cada módulo acessado — mesclar APIs e rotas descobertas
6. Em SPA — usar `pushState` controlado para paths presentes em `routes.txt` ainda não cobertos (**proibido em MPA**)

**Matriz de disparo de parâmetros** (obrigatória): em cada módulo, grave uma amostra por tipo de ação e faça **diff entre múltiplas amostras**:

| Ação | Parâmetros normalmente adicionados |
|---|---|
| Carga inicial da lista | Paginação + filtros padrão |
| Clique em busca | `keyword`, `filter` |
| Filtro avançado | Campos opcionais adicionais |
| Criar/Editar | Entidade completa |
| Lote/Exportar/Ordenar | `ids[]`, `exportType`, `sortField` |

**Mesmo sob stubs, o corpo e os cabeçalhos de saída (outbound) continuam reais** — use sempre a requisição enviada como fonte de verdade. Salve em `scan_raw.json`, `param_samples.json` e `api_detail.json`.

- **Vue**: `neutralizeVueRouter: true` + `preload` em `document-start`
- **React**: `routes.txt` + cliques na barra lateral + `pushState`
- **both**: execute primeiro 3a (`depth`) e em seguida 3b (`coverage`)

---

## Fase 4 — Reconstrução da Árvore de Permissões

**Gatilho**: páginas de módulo permanecem em branco ou toda rota dispara apenas chamadas de bootstrap (ex.: locale) → o portão de conteúdo ainda não foi superado.

| Sintoma | Significado |
|---|---|
| Entrou no shell | Portão de renderização + portão de interceptador superados |
| Itens faltando na barra lateral ou tela vazia ao clicar | Estrutura do stub ou códigos de permissão incompletos |
| Toda rota emite as mesmas poucas APIs | Checagem `v-if permission` não satisfeita |
| `routes.txt` tem muito menos rotas do que o bundle | Necessário complementar a partir do módulo de autenticação |

```bash
grep -rhoaE '"/api[^"]*(permission|perm|role|menu|acl)[^"]*"' OUTDIR/js/*.js | sort -u | head -30
grep -rhoaE 'userRouteAuth|getResultTree|routeMap|routeLink|menuList|authList' OUTDIR/js/*.js | head -20
```

Cadeia típica: `role_permissions` (códigos planos) + `permissions/all` (árvore) → `getResultTree` → `userRouteAuth[CODE].url`.

```bash
python3 recon/extract_route_map.py recon/js recon/
python3 recon/build_perm_tree.py recon/js recon/ --config recon/config.json
```

Artefatos intermediários: `route_map.json`, `userRouteAuth.json`, `permissions_tree.json`, `*_stub.json` e `perm_codes_all.txt`.

Validação dos stubs: `response_code` externo coerente com o portão de interceptador; códigos planos alinhados com a árvore; `routes` cobrindo todos os links de `route_map`.

Após atualizar `config.json`, **reexecute a Fase 3**. Em SPAs grandes, ajuste `waitUntil`, `routeTimeout` e `perRouteMs` (ver Seções A3/I em [reference.md](reference.md)).

---

## Fase 5 — Consolidação e Relatório

### Tabela de Artefatos

| Arquivo | Fase | Conteúdo |
|---|---|---|
| `js/`, `api_static.txt`, `routes.txt`, `chunkmap.txt` | 1 | Bundles estáticos e paths extraídos |
| `param_candidates.json` | 1b | Candidatos estáticos de campos de parâmetros |
| `config.json` | 2 | Três portões + configuração de runtime |
| `runtime_api.json` | 3a | Gravação detalhada de `depth` (incluindo WS/SSE) |
| `param_samples.json`, `scan_raw.json`, `api_detail.json` | 3b | Múltiplas amostras, log de cliques e detalhes |
| `route_map.json` etc. | 4 | Arquivos intermediários da árvore de permissões (se executada) |
| `params_merged.json` | 5 | Parâmetros consolidados + nível de confiança |
| `api_merged.txt` | 5 | `METHOD /path [params] [static\|runtime\|both]` |
| `site_map.json` | 5 | Rotas, APIs, parâmetros, funcionalidades e limitações |
| **`insert_assets`** | 5 | Persistência de todos os serviços e endpoints descobertos na base de ativos |

### 5b — Consolidação de Parâmetros

Execute diff a partir de `param_samples.json` (**não há script genérico de merge**). Siga as regras de confiança na Seção J7 de [reference.md](reference.md) (`Alta` / `Média` / `Baixa` / `Aguardando disparo`).

### 5c — Inferência por Erros

Dentro do escopo autorizado, é permitido enviar requisições incompletas para observar erros `400` (**trata-se de reconhecimento de parâmetros, não teste de vulnerabilidade**), como `field 'x' is required` ou valores de enum inválidos. Atenção a wrappers como `data`, `variables` e `bizData` antes da criptografia.

O relatório final deve registrar: `runtimeMode`, contagem de APIs estáticas e de runtime, nível de confiança dos parâmetros, módulos não cobertos e resumo das alterações em `CHANGES.md` frente aos scripts de referência.

Estrutura recomendada para `site_map.json`:

```json
{
  "site": "https://example.com",
  "runtimeMode": "both",
  "appType": "vue-spa",
  "routeGuardStrategy": ["nav-neutralize", "L1-auth", "L2-patch", "forward"],
  "apisFromStatic": [],
  "apisFromRuntime": [],
  "apis": [],
  "params": [{ "method": "POST", "path": "/api/user/list", "transport": "json", "fields": [] }],
  "frontendRoutes": [],
  "routesVerifiedByClick": [],
  "featuresTriggered": [],
  "limitations": ""
}
```

Campos adicionais e receitas de `grep` estão em [reference.md](reference.md).

---

## Notas Gerais

- **Independente de framework**: o método de lazy load funciona de forma equivalente em webpack, Vite e Angular
- **Protocolos de transporte**: REST/JSON, GraphQL, WebSocket e SSE; gRPC-web fora de escopo
- **SSR**: `fetch` do lado cliente é gravável; RSC/Server Actions não são totalmente enumeráveis
- **Pontos cegos**: JSVMP, WASM e validação rígida de HMAC/mTLS → apoiar-se na análise estática e documentar limitações
- **Pontos cegos de parâmetros**: campos condicionais, parâmetros ocultos e montagem em WASM → marcar como "Aguardando disparo" ou "Inalcançável"
- **A análise estática é a rede de segurança**: mesmo quando o runtime for bloqueado, a análise estática continua enumerando endpoints

---

## Recursos Adicionais

- Receitas de `grep`, template de `config.json`, solução de problemas, hooks, engenharia reversa de parâmetros (Seção J) e template de `site_map`: **[reference.md](reference.md)**
- Caminhos dos scripts de referência na tabela de [Scripts e Gates de Controle](#scripts-e-gates-de-controle)
