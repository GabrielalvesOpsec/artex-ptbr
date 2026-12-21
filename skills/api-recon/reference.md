# api-recon — Manual de Referência

Receitas de `grep`, template de `config.json` e solução de problemas. Todos os comandos `grep` são executados contra o diretório `js/`. Quando o bundle estiver em uma única linha, pode-se usar `js-beautify` ou `sed 's/}/}\n/g'`, mas normalmente um `grep` bruto com janela de contexto já basta.

## Notas sobre os scripts

Todos os arquivos em `scripts/` são **templates de referência** e devem ser adaptados ao site alvo antes da execução. Pontos típicos de ajuste:

| Script | Ajustes mais comuns |
|---|---|
| `harvest_static.py` | Regex de endpoints, parsing de manifest webpack/Vite, `publicPath` de micro-frontends, retry/concorrência |
| `runtime_harvest.js` | Nomes de campos e valor de sucesso em `neutralize`, regras de match e estrutura de `body` em stubs, origem de `routes`, gravação de WS, `waitUntil`/`routeTimeout`/`proxy` |
| `preload.js` | `loginPathRe`, stubs L1, `neutralize.fields`, `apiPattern`, ativação de L3, `recordDetail`, `observe.*`, `neutralizeVueRouter` |
| `spider_mpa.py` | `--exclude` para links destrutivos, cookies, `depth`/`max`, filtro de mesmo domínio |
| `extract_route_map.py` | Regex de `routeMap` / `routeLink`, padrão de nomes de chaves (`KEY`) |
| `build_perm_tree.py` | Parsing de `userRouteAuth`, heurística de hierarquia `ROOTS`/`PREFIX_PARENT`, nomes dos campos externos do stub |
| `config.json` | Ponto único para todos os parâmetros específicos do alvo acima |

Recomenda-se colocar os arquivos ajustados no diretório de trabalho da tarefa (ex.: `recon/`) e registrar no relatório quais mudanças foram feitas em relação aos scripts de referência.

---

## A. Engenharia reversa dos três portões

### A1. Portão de renderização — "Como a aplicação decide que está autenticada?"

```bash
grep -rhoaE '.{0,40}(isLogin|isAuthenticated|loggedIn|hasLogin|requireAuth)\b.{0,80}' js | head
grep -rhoaE 'function (getUser|getToken|getAuth)[0-9]?\([^)]*\)\{.{0,200}' js | head
grep -rhoaE '(localStorage|sessionStorage)\.getItem\("[^"]+"\)' js | sort -u
grep -rhoaE '(Cookies?|cookie)\.(get|load)\("[^"]+"\)' js | sort -u
grep -rhoaE '\batob\(|JSON\.parse\(|jwt|decode' js | head
```

Rastreie a cadeia `isLogin = f(getUser())` → `getUser = decode(storage.read(KEY))` para identificar a **chave de armazenamento**, o **contêiner** (Cookie vs `localStorage`) e a **codificação**:

| Codificação | Como simular no `config.json` |
|---|---|
| String em texto claro / `"1"` / token | `"value": "anything-truthy"` |
| `JSON.parse(x)` | `"value": "json:{\"id\":1,\"username\":\"admin\"}"` |
| `JSON.parse(atob(x))` | `"value": "b64json:{\"id\":1,\"username\":\"admin\"}"` |
| JWT | JWT sem assinatura / `alg:none`, ou assinado com chave encontrada no bundle |
| Criptografado (SM2/AES/RSA) | Procurar chave hardcoded; se o portão exigir apenas um blob decodificável, é possível simular; caso contrário, recuar para análise estática |

→ Preencher `cookies` / `localStorage`.

### A2. Portão de interceptador — "O que dispara o redirecionamento para `/login`?"

```bash
grep -rhoaE '.{0,60}(interceptors\.response|axios|request\.use).{0,120}' js | head
grep -rhoaE '.{0,40}(response_code|errcode|errno|\bcode\b|\bret\b|\bstatus\b)\s*[=!]==?\s*[\-0-9]{1,4}.{0,60}' js | head -20
grep -rhoaE '.{0,40}(nao.?autenticado|sessao.?expirada|faca.?login|unauthorized|login.?required|forbidden|token.{0,10}invalid).{0,40}' js | head
grep -rhoaE '.{0,30}(location\.href|router\.(push|replace)|navigate)\([^)]*login[^)]*\)' js | head
```

Identifique: **nome do campo**, **valor de sucesso** (geralmente `0` ou `200`) e **valores de falha que disparam redirecionamento**. Valide com uma sessão fictícia:

```bash
curl -sk -X POST -H 'Cookie: <fakekey>=junk' https://target/api/<protected> -d '{}' -H 'Content-Type: application/json'
```

→ Preencher `neutralize.fields` + `neutralize.success`.

### A3. Portão de conteúdo — "De onde vêm os menus e permissões?"

```bash
grep -rhoaE '"/api[^"]*(permission|perm|role|menu|acl|resource|nav)[^"]*"' js | sort -u
grep -rhoaE '.{0,30}(menus|permissions|menuList|routeList|authList|role_permissions)\b.{0,120}' js | head
grep -rhoaE 'userRouteAuth|getResultTree|routeMap|routeLink|hasPermission|checkAuth' js | head
grep -rhoaE '([A-Z_][A-Z0-9_]*):\{name:"[^"]*",link:"/[^"]+"\}' js | head
```

**Duas camadas de dados** (comuns em painéis corporativos):

| API | Payload típico | Consumidor |
|---|---|---|
| `.../role_permissions` | `{ permissions: string[], role_type }` | Guardas de rota, ACL de botão |
| `.../permissions/all` | `tree[{ code, position, children }]` | Renderização do menu lateral |
| `userRouteAuth` no bundle | `{ CODE: { url, name? } }` | Mapeamento `code` → rota frontend |
| `routeMap` no bundle | `{ KEY: { name, link } }` | Resolução de aliases (ex.: webpack `o.DASHBOARD`) |

Leia o código consumidor para confirmar como `getResultTree(tree, permissions)` filtra os nós e qual campo `v-if` / `hasAuth(code)` verifica.

**Simulação manual** (sites pequenos): monte um payload permissivo → `stubs`.

**Reconstrução completa da árvore de permissões** (sites grandes, quando a barra lateral ou submódulos continuam em branco): veja a **Seção I**.

---

## B. Template de `config.json`

```json
{
  "baseUrl": "https://target/",
  "runtimeMode": "both",
  "chromium": "/usr/bin/chromium",

  "cookies": [
    { "name": "auth", "value": "b64json:{\"id\":1,\"username\":\"admin\",\"role\":\"admin\",\"func\":{},\"permissions\":[\"*\"]}" }
  ],
  "localStorage": { "token": "faketoken", "isLogin": "1" },

  "neutralize": {
    "fields": ["response_code", "code", "errno", "ret", "status"],
    "success": 0,
    "flags": { "success": true, "message": "ok" }
  },
  "forward": true,
  "loginUrlPattern": "/login",
  "apiPattern": "/api/|/rest/|/graphql",

  "mockTier": "L1+L2",
  "recordDetail": true,
  "observe": {
    "storageReads": false,
    "cookieReads": false,
    "xhrHeaders": true
  },
  "neutralizeVueRouter": true,
  "stubs": [
    {
      "match": "permissions/all|/menu|role_permissions",
      "body": {
        "response_code": 0, "code": 0,
        "data": {
          "permissions": ["*"],
          "menus": [
            { "name": "dashboard", "path": "/dashboard", "show": true, "children": [] },
            { "name": "alert", "path": "/alert", "show": true, "children": [] }
          ]
        }
      }
    }
  ],

  "explore": {
    "clickTabs": true,
    "clickTables": true,
    "pushStateFallback": true,
    "maxMenuItems": 50
  },

  "routes": ["/dashboard", "/alert", "/asset", "/device", "/report", "/config", "/system"],
  "waitMs": 1500, "perRouteMs": 900, "headless": true,
  "waitUntil": "domcontentloaded",
  "routeTimeout": 12000,
  "proxy": "",

  "captureResponses": true, "recordWs": true, "respMax": 600
}
```

Descrição dos campos:
- `runtimeMode`: `depth` (Puppeteer), `coverage` (browser MCP) ou `both`
- Prefixos em `cookies[].value`: `b64json:` → base64(JSON); `json:` → JSON bruto; sem prefixo → literal
- `forward: true` encaminha requisições reais e reescreve os campos de código; `false` usa stub totalmente offline
- `mockTier`: níveis ativados no `preload` no modo `coverage`, ex.: `L1+L2`, `L1+L2+L3`
- `routes` vem de `routes.txt`; após simular o menu, o harness adiciona automaticamente os `<a href>`
- `captureResponses` / `recordWs` valem apenas no modo `depth`
- `waitUntil`: em SPAs grandes, use `domcontentloaded` para evitar travamentos com `networkidle2`
- `routeTimeout`: timeout de `page.goto` por rota (em ms)
- `proxy`: flag `--proxy-server` do Puppeteer; também aceita `HTTP_PROXY` / `HTTPS_PROXY`

### B1. Template de stub duplo (`role_permissions` + `permissions/all`)

```json
"stubs": [
  {
    "match": "role_permissions",
    "body": {
      "response_code": 0,
      "data": {
        "permissions": ["MONITOR", "MONITOR_ALERT", "THREAT", "ASSETS_RISK"],
        "role_type": "SUPER_ADMIN"
      }
    }
  },
  {
    "match": "permissions/all",
    "body": {
      "response_code": 0,
      "data": [
        {
          "code": "MONITOR",
          "position": 1,
          "children": [
            { "code": "MONITOR_ALERT", "position": 1, "children": [] }
          ]
        }
      ]
    }
  }
]
```

Os nomes dos campos externos (`response_code` / `code` / `data`) devem coincidir com o portão de interceptador (A2); `permissions` deve cobrir todos os códigos folha (`leaf code`) da árvore.

---

## C. Modo `coverage`: configuração do `preload`

Edite o objeto `CONFIG` no topo de `scripts/preload.js`, ou substitua-o antes de injetar via CDP:

```javascript
const CONFIG = {
  loginPathRe: /\/(login|signin)(\/|$|\?)/i,
  mockTier: 'L1+L2',
  forward: true,
  recordDetail: true,
  extractUrlsFromResponse: true,
  neutralizeVueRouter: true,
  observe: { storageReads: false, cookieReads: false, xhrHeaders: true },
  neutralize: { fields: ['response_code', 'code'], success: 0 },
  stubs: [ /* igual aos stubs de config.json */ ],
  apiPattern: /\/(api|apis|v\d+|dev|internal|graphql)\//i,
};
```

Verificação: `window.__API_RECON_PRELOAD__ === true` e `pathname` estável.

Exportar os resultados gravados:

```javascript
JSON.stringify({
  apis: [...window.__API_RECON_LOG__],
  detail: window.__API_RECON_DETAIL__,
  routes: [...(window.__API_RECON_ROUTES__ || [])],
  observe: window.__API_RECON_OBSERVE__,
}, null, 2)
```

---

## D. Capacidades de Hook em `preload` / `runtime_harvest`

Capacidades nativas de hook no navegador em `preload` (`coverage`) e `runtime_harvest` (`depth`):

| Capacidade de Hook | Valor para descoberta de API | Cobertura |
|---|---|---|
| Hook `fetch` / `XHR.open` | Registra URL/método das requisições | ✅ `recordDetail` + `__API_RECON_LOG__` |
| Hook `XHR.setRequestHeader` | Descobre cabeçalhos como `Authorization` | ✅ `observe.xhrHeaders` |
| Hook leitura de `localStorage`/cookie | Confirma nomes das chaves de sessão | ⚠️ Opcional via `observe.storageReads/cookieReads` |
| Obtenção de rotas Vue | Completa `frontendRoutes` | ✅ `__API_RECON_ROUTES__` (rotas carregadas) |
| Neutralização de guardas Vue Router / bloqueio de redirect para login | Abre módulos e dispara chamadas de API | ✅ `neutralizeVueRouter` + neutralização de redirect nativo |
| Obtenção de rotas React | Complementa rotas | ⚠️ Estática + cliques; sem hook dedicado |
| Bloqueio de navegação (path de login) | Mantém a página ativa para análise | ⚠️ Bloqueia apenas path de login, evitando barrar fluxos de negócio |
| Hook de bibliotecas criptográficas (CryptoJS/SM etc.) | Parâmetros cifrados → body de API em texto claro | ❌ Requer hook manual na entrada da função de cifra; documentar no config |
| Contorno de anti-debugging | Sem isso o runtime não captura APIs | ❌ Requer tratamento manual; análise estática continua disponível |

---

## E. Regex para extração de endpoints (quando a estática trouxer pouco)

Afrouxe `extract_endpoints` em `harvest_static.py`, ou execute manualmente:

```bash
grep -rhoaE '"/[a-z][A-Za-z0-9_/\-]{3,}"' js | sort -u
grep -rhoaE '/api/[a-zA-Z0-9_./-]+' js | sort -u
```

---

## F. Solução de Problemas

| Sintoma | Causa → Ação |
|---|---|
| Poucas APIs estáticas | Dialeto de endpoint incompatível → afrouxar regex (Seção E) |
| Número de chunks ≪ manifest | Chunks apenas CSS ou não publicados; 404 já tentado novamente |
| Runtime ainda exibe tela de login | Portão de renderização incorreto → revisar A1: chave, contêiner, codificação, domínio |
| Entra no shell, mas módulo fica vazio | Portão de conteúdo → simular menu (A3); caminhos em `routes` podem estar incorretos |
| Cada rota só chama bootstrap/locale | Códigos de permissão incompletos → reconstruir árvore (Seção I); checar stub duplo `role_permissions` + `permissions/all` |
| Barra lateral tem itens, mas subpágina fica vazia | Falta nó intermediário na árvore ou código diverge de `userRouteAuth` |
| Toda API redireciona para login | Portão de interceptador → validar `neutralize`; campos aninhados podem exigir ajuste no walk |
| 0 frames de WS | Assinatura só ocorre após interação do usuário; aumentar `perRouteMs` |
| Corpo de resposta vazio | Respostas reais só são registradas com `forward: true` |
| Chromium ausente | Instalar chromium ou definir `config.chromium` / `CHROMIUM` |
| Muitos mocks, mas ainda volta ao login | Hook injetado tarde ou faltou setter de `location.href` → usar `document-start` + `preload` |
| Listas todas vazias | Normal no L3 com arrays vazios; continuar clicando em abas/configurações/detalhes |
| Action do Redux confundida com rota | Filtrar paths internos com `get`/`set`/`change`/`clear`/`toggle`/`upload` |
| Vue continua redirecionando para login | `preload` não entrou em `document-start` → ajustar momento de injeção; ou limpar guardas manualmente se `neutralizeVueRouter: false` |
| URL presente na resposta, mas fora do log | Ativar `extractUrlsFromResponse`; ou extrair manualmente de `__API_RECON_DETAIL__` |
| Nome do header `Authorization` desconhecido | Ativar `observe.xhrHeaders` ou inspecionar no DevTools |
| Runtime muito lento / timeout | Trocar `waitUntil` para `domcontentloaded`; reduzir `routeTimeout`; evitar `networkidle2` |
| Falha de conexão com proxy | Verificar `proxy` / variáveis de ambiente; alinhar porta entre Puppeteer e `curl` |

---

## G. Alvos endurecidos (`hardened`)

Quando o servidor valida a sessão passo a passo (cookies assinados impossíveis de simular, menus renderizados no servidor que não aceitam stub), o runtime naturalmente para no shell:

- **A análise estática já basta para enumerar endpoints** — os caminhos dos módulos estão no código
- Se a autorização permitir, execute o mesmo harness com uma **sessão real**: `forward: true` e sem `neutralize`, capturando métodos, parâmetros e respostas reais

---

## H. Checklist de execução única

1. Confirmar o escopo autorizado
2. **Ler** `scripts/harvest_static.py` → ajustar ao alvo → executar → revisar `api_static.txt` e `routes.txt`
3. **Fase 1b**: expandir janela ao redor do path + camada de binding → `param_candidates.json` (Seção J)
4. Reverter A1/A2/A3 → criar `config.json` específico do site
5. **Ler e ajustar** `runtime_harvest.js` / `preload.js` antes de executar
6. `runtimeMode=depth`: `npm install` → executar o script de harvest ajustado
7. `runtimeMode=coverage/both`: injetar o `preload` ajustado em `document-start` → enumeração dinâmica via browser MCP + **matriz de disparo de parâmetros**
8. Se os módulos não renderizarem → **Seção I (reconstrução da árvore de permissões)** → atualizar stubs → reexecutar
9. Diff com múltiplas amostras + inferência por erros → `params_merged.json`
10. Consolidar → `site_map.json` + `api_merged.txt`, documentando claramente cobertura, lacunas e mudanças nos scripts

---

## I. Reconstrução da árvore de permissões (aprofundamento da Fase 4)

Use quando simular um simples `menus: [{ path, show: true }]` não funcionar e os submódulos continuarem sem montar.

### I1. Localizar o módulo de autenticação

```bash
grep -l 'userRouteAuth' js/*.js
grep -l 'routeMap\|routeLink' js/*.js
grep -rhoaE 'getResultTree|role_permissions|permissions/all' js | head
```

Registre: **path da API de permissões**, **nomes dos campos da resposta** e **nome do chunk consumidor**.

### I2. Extrair `routeMap`

```bash
python3 scripts/extract_route_map.py recon/js recon/
# Gera recon/route_map.json
```

Se aparecer `[!] no routeMap pattern found`, afrouxe a regex em `extract_route_map.py` ou faça `grep` manual:

```bash
grep -rhoaE '([A-Z_][A-Z0-9_]*):\{name:"[^"]*",link:"/[^"]+"\}' js | head -20
```

### I3. Construir árvore de permissões + stubs

```bash
python3 scripts/build_perm_tree.py recon/js recon/ --config recon/config.json
```

Lógica do script:
1. Faz parsing de `userRouteAuth={MONITOR:{url:...},...}` (incluindo aliases webpack como `He=o.DASHBOARD`)
2. Usa `route_map.json` para resolver aliases → paths reais
3. Infere o nó pai pelo prefixo do código (`MONITOR_ALERT` → `MONITOR`)
4. Gera `permissions_tree.json`, `permissions_all_stub.json` e `role_permissions_stub.json`
5. Com `--config`, grava automaticamente os `stubs` e expande `routes` no `config.json`

**Ajustar por alvo** (no topo do script):
- `DEFAULT_ROOTS`: lista de códigos de módulos raiz
- `DEFAULT_PREFIX_PARENT`: mapeamento `PREFIX_` → nó pai
- `DEFAULT_EXTRA_PARENT`: nós órfãos sem relação por prefixo

### I4. Validar consistência dos stubs

```bash
# A quantidade de permissions deve ficar próxima ao número de entradas de userRouteAuth
wc -l recon/perm_codes_all.txt
# routes deve cobrir todos os links de route_map
python3 -c "import json; m=json.load(open('recon/route_map.json')); r=set(json.load(open('recon/config.json'))['routes']); print('missing', [v['link'] for v in m.values() if v['link'] not in r])"
```

### I5. Reexecutar runtime e comparar

```bash
node recon/runtime_harvest.js recon/config.json
# Comparar contagem de runtime_api.json antes e depois; checar se /attack, /asset etc. passam a emitir APIs do módulo
```

| Antes do forge | Depois do forge (sucesso) |
|---|---|
| Mesmas 3–5 chamadas bootstrap em toda rota | Rotas diferentes disparam APIs de módulos diferentes |
| Apenas `/api/locale/language` | Aparecem endpoints `/api/web/...` dos módulos |
| `routes.txt` com poucas rotas | `routes` com 80–110+ rotas vindas de `route_map` |

### I6. Se ainda falhar

- **Modo `coverage`**: clique na barra lateral e nas abas; o gating de permissão pode disparar somente após interação
- **Campos do stub**: compare o aninhamento do stub com a resposta real (via `curl` com sessão válida)
- **Guardas extras**: procure `hasPermission|checkRole|func.` para checagens em nível de botão e expanda `role_permissions.permissions`
- **Fallback estático**: os paths das APIs continuam em `api_static.txt`; o runtime apenas complementa método/body; mantenha parâmetros em `param_candidates.json` + amostras coletadas

---

## J. Engenharia reversa de parâmetros (Fases 1b / 5b / 5c)

**Metodologia, não um script genérico.** Para paths, use regex; para parâmetros, combine janela de contexto + cadeia de binding na UI + diff de múltiplas amostras + inferência por erros.

### J1. Expansão de janela a partir do path

```bash
# Usando um path conhecido da Fase 1 como âncora
grep -n '"/api/user/list"' js/*.js
grep -rhoaE '.{0,120}("/api[^"]+").{0,200}' js | head
grep -rhoaE '(params|data|body|payload)\s*:\s*\{' js | head
grep -rhoaE '(get|post|put|delete|patch)\([^,]+,\s*\{' js | head
```

### J2. Camada de wrapper e formato de transporte

```bash
# axios / request centralizado
grep -rhoaE '(axios|request)\.(get|post|put|delete|patch)\(' js | head
grep -rhoaE 'interceptors\.(request|response)' js | head

# GraphQL
grep -rhoaE '(query|mutation)\s+\w+|gql`|graphql\(' js | head
grep -rhoaE '\$[a-zA-Z_]+\s*:\s*(Int|String|Boolean|\[)' js | head

# FormData / multipart
grep -rhoaE 'FormData|\.append\(' js | head

# Parâmetros de rota
grep -rhoaE 'path:\s*"/[^"]*:[^"]+"' js | head
grep -rhoaE 'useParams|route\.params|\$route\.params' js | head
```

### J3. Portões de validação — obrigatoriedade / formato / enums

```bash
grep -rhoaE '(required|message|pattern|enum|validator)\s*:' js | head
grep -rhoaE 'yup\.|zod\.|async-validator|Form\.Item|a-form-item|el-form-item' js | head
grep -rhoaE 'rules\s*:\s*\[|name:\s*["\'][a-zA-Z_]+["\']' js | head
grep -rhoaE 'label.*value|options\s*:\s*\[' js | head
```

### J4. Camada de binding — formulário → API

```bash
grep -rhoaE 'onFinish|handleSubmit|getFieldsValue|validateFields' js | head
grep -rhoaE '(pick|omit|transform|dayjs|moment)\(' js | head
```

Complemento em runtime: DevTools → Network → requisição → **Initiator** (call stack) subindo de `fetch`/`send` até a função que monta o payload.

### J5. Parâmetros criptografados

```bash
grep -rhoaE 'encrypt|decrypt|sign|CryptoJS|sm2|sm3|sm4|RSA|AES' js | head
```

**Não tente adivinhar campos olhando texto cifrado** — faça hook na **entrada** da função de cifra para registrar o payload em texto claro antes da criptografia; documente em `config.json` / `param_candidates.json`.

### J6. Matriz de disparo de parâmetros (obrigatória na Fase 3)

Para cada módulo, registre uma chamada por ação e compare o `body`/`query`:

| Ação | O que observar |
|---|---|
| Carga inicial da lista | Valores padrão de paginação |
| Busca | `keyword`, `filters` |
| Filtro avançado | Campos opcionais |
| Criar/Editar | Entidade completa |
| Lote/Exportar | `ids[]`, `exportType` |
| Ordenação/Paginação | `sortField`, `order` |

Saída em `param_samples.json`: `[{ "path", "method", "action": "search", "body", "query", "headers" }]`

### J7. Regras de confiança

| Confiança | Critério |
|---|---|
| **Alta** | Callsite estático + ≥2 amostras runtime consistentes |
| **Média** | Apenas estática, ou apenas 1 amostra runtime |
| **Baixa** | Inferido por resposta/erro, sem segunda verificação |
| **Aguardando disparo** | Campo conhecido na estática, mas UI/permissão não foi exercitada |

### J8. Receitas rápidas por cenário

| Cenário | Ordem |
|---|---|
| Listagem REST | J1 objeto de payload → J6 quatro diffs → J3 rules |
| Formulário criar/editar | J3 `name` do Form → J4 cadeia de submit → envio em runtime + campos vazios para ver 400 |
| GraphQL | J2 declarações de `variables` → runtime gravando `variables` de cada operação |
| Body cifrado | J5 hook na entrada → campos antes da cifra são os parâmetros reais |

### J9. Mapeamento com as fases do `api-recon`

| api-recon | Reconhecimento de parâmetros |
|---|---|
| Fase 1 estática | J1 expansão de janela |
| Fase 2 A2 interceptador | Campos injetados globalmente (`tenantId`, `sign`) |
| Fase 3 runtime | J6 matriz de disparo + `param_samples.json` |
| Fase 4 árvore de permissões | Formulários variam por módulo → permissão completa libera todos os campos |
| Fase 5 consolidação | `params_merged.json` + confiança; não defina obrigatoriedade com amostra única |

### J10. Solução de Problemas

| Sintoma | Ação |
|---|---|
| Campo existe na estática, nunca aparece no runtime | Marcar como "Aguardando disparo"; completar árvore de permissões / abrir filtro avançado / acionar cada opção de `select` dependente |
| Mesmo path com formatos de body diferentes | Normal — registrar por `action`, sem forçar merge de schema |
| Resposta stub é fictícia, mas preciso ver os params | **Olhe a requisição de saída** (`body`/`headers`), não deduza a partir da resposta do stub |
| Erro 400 cita campo aninhado | Observar wrapper externo `data`/`bizData`/`variables` |
| GraphQL mostra apenas nome da operação | Expandir o JSON de `variables`; na estática, procurar `$var: Type` |

---
