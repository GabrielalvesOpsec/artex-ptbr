---
name: scopesentry
description: Gerencie a plataforma de varredura de segurança ScopeSentry via MCP (projetos, tarefas, templates, ativos e nós).
mcps: ScopeSentry
---

# Guia de Uso do ScopeSentry MCP

Voltado para usuários de uma **instância ScopeSentry já implantada**. Conecte-se à plataforma pelo ARTEX (ou outro cliente MCP compatível), sem necessidade do código-fonte local.

## 1. Preparação

### 1.1 Confirmar que o serviço está acessível

- Interface Web padrão: `http://<host>`
- Endpoint MCP: `http://<host>/mcp` (se houver proxy reverso ou proxy frontend na frente, use o endereço `/mcp` real)

### 1.2 Criar uma API Key

1. Faça login na interface Web do ScopeSentry pelo navegador
2. Acesse a página de gerenciamento de **API Key** para criar uma chave (ou utilize a API fornecida pelo administrador)
3. Salve a string `ssk_...` retornada (**exibida apenas uma vez**)

### 1.3 Configurar o MCP no ARTEX (ou outro cliente MCP)

No painel do ARTEX, acesse **Sistema → Configurações → Servidor MCP** (ou no cliente MCP de sua preferência) e configure o servidor `ScopeSentry` com transporte HTTP:

```json
{
  "mcpServers": {
    "scopesentry": {
      "url": "http://<seu-host>:8082/mcp",
      "headers": {
        "X-API-Key": "ssk_sua_chave"
      }
    }
  }
}
```

Também é possível usar: `Authorization: Bearer ssk_sua_chave`

Após concluir a configuração, salve/reinicie a conexão MCP e confirme que ferramentas como `list_projects` e `list_assets` aparecem disponíveis.

---

## 2. Visão Geral das Ferramentas

| Ferramenta | Finalidade |
| ---------------------- | ----------------- |
| `list_projects` | Árvore de projetos agrupada por tag (inclui ID do projeto) |
| `list_projects_data` | Lista paginada de projetos, com busca por nome |
| `get_project` | Detalhes do projeto |
| `create_project` | Criar novo projeto |
| `list_tasks` | Lista de tarefas de varredura |
| `get_task` | Detalhes da tarefa |
| `list_scan_templates` | Lista de templates de varredura |
| `get_scan_template` | Detalhes do template |
| `list_plugin_modules` | Nomes dos módulos do pipeline de varredura |
| `list_plugins` | Plugins disponíveis (inclui hash e parâmetros padrão) |
| `create_scan_template` | Criar template de varredura |
| `create_scan_task` | Criar tarefa de varredura |
| `list_assets` | Consultar diversos tipos de ativos (lista paginada) |
| `count_assets` | Contar ativos (`/api/assets/common/total`) |
| `get_asset_detail` | Detalhes de ativo ou vulnerabilidade |
| `add_asset_tag` | Adicionar tag a um ativo |
| `list_nodes` | Lista de nós de varredura |

Os parâmetros de cada ferramenta seguem o schema descrito no MCP; a sintaxe de `search` e `filter` é idêntica em `list_assets` e `count_assets`. Antes de consultar ativos, recomenda-se ler a descrição de `list_assets`.

Quando precisar saber o total de registros, use `count_assets` (correspondente ao endpoint de total da paginação Web) em vez de paginar repetidamente com `list_assets`.

---

## 3. Fluxos de Trabalho Comuns

### 3.1 Consultar ativos por projeto

Quando o usuário ou o contexto **já tiver um projeto definido**, dê preferência a incluir `filter.project` para reduzir o escopo e evitar respostas lentas por excesso de dados entre projetos. Se não houver projeto explícito, o filtro de projeto não é obrigatório.

1. Use `list_projects` ou `list_projects_data` para obter o **ObjectID** do projeto alvo (`id` / `children[].value`)
2. Passe `filter.project` em `list_assets` (**deve ser o ID, nunca o nome exibido do projeto**)

```json
{
  "asset_type": "asset",
  "pageIndex": 1,
  "pageSize": 20,
  "search": "domain=^example.com",
  "filter": {
    "project": ["<ObjectID-do-projeto>"]
  }
}
```

### 3.2 Criar tarefa de varredura

1. Use `list_nodes` para obter os nomes dos nós online
2. Use `list_scan_templates` ou `create_scan_template` para obter o **ObjectID** do template
3. Em `create_scan_task`: `name` e `node` são obrigatórios; em `template`, informe o ID do template (nunca o nome)

**Origem dos alvos `targetSource` (igual à interface Web):**

| targetSource | Descrição | Parâmetros obrigatórios |
| --- | --- | --- |
| `general` | Informar alvos diretamente | `target` |
| `project` | Ler alvos a partir do projeto | `project` (array de ObjectID de projetos) |
| `asset` | Buscar na base de ativos Web | `search`; opcionais: `project`, `filter`, `targetNumber` |
| `RootDomain` | Buscar na base de domínios raiz | `search`; opcionais: `project`, `filter`, `targetNumber` |
| `subdomain` | Buscar na base de subdomínios | `search`; opcionais: `project`, `filter`, `targetNumber` |
| `UrlScan` | Buscar nos resultados de varredura de URL | `search`; opcionais: `project`, `filter`, `targetNumber` |
| `*Source` (ex.: `subdomainSource`) | Criar a partir de "seleção/busca" na página de ativos | `search` quando `targetTp=search`; `targetIds` quando `targetTp=select` |

**Exemplo — varredura direta de domínios raiz:**

```json
{
  "name": "example-coleta-subdominios",
  "node": ["node-1"],
  "template": "<ObjectID-do-template>",
  "targetSource": "general",
  "target": "example.com\nfoo.com",
  "project": ["<ObjectID-do-projeto>"]
}
```

**Exemplo — continuar varredura a partir da base de subdomínios (filtrando pelo nome da tarefa anterior):**

```json
{
  "name": "example-portas-e-vulns",
  "node": ["node-1"],
  "template": "<ObjectID-do-template-modulos-seguintes>",
  "targetSource": "subdomain",
  "search": "task==\"example-coleta-subdominios\"",
  "project": ["<ObjectID-do-projeto>"]
}
```

### 3.3 Coleta completa de informações de domínio raiz (recomendado em duas fases)

Quando a entrada for um **domínio raiz** e o objetivo for realizar **coleta completa de informações**, recomenda-se dividir em duas varreduras em vez de executar o pipeline inteiro de uma só vez.

**Motivo:** tarefas distribuídas são despachadas por **alvo individual**. Quando um domínio raiz é enviado como alvo, o nó que o recebe também executa os módulos seguintes para todos os subdomínios descobertos, o que gera desbalanceamento de carga, lentidão e maior chance de falhas.

**Boa prática:**

1. **Fase 1 — apenas coleta de subdomínios**
   - `targetSource`: `general`
   - `target`: todos os domínios raiz (um por linha)
   - Template: habilitar apenas `SubdomainScan` e `SubdomainSecurity` (enumeração + takeover de subdomínio)
   - Aguarde a conclusão da tarefa usando `get_task`

2. **Fase 2 — módulos seguintes**
   - `targetSource`: `subdomain`
   - `search`: `task=="<nome-da-tarefa-fase-1>"` (correspondência exata do nome da tarefa)
   - Opcional: `project` para restringir o escopo
   - Template: varredura de portas, mapeamento de ativos, varredura de vulnerabilidades etc. (pode omitir `SubdomainScan`)
   - Os subdomínios são distribuídos como alvos independentes entre os nós, aumentando muito o paralelismo

Também é possível filtrar pelo nome da tarefa na página de ativos "Subdomínios" da interface Web e usar "Criar tarefa a partir de subdomínios", com o mesmo efeito.

```mermaid
flowchart LR
  A["Lista de domínios raiz"] --> B["Fase 1: general + SubdomainScan"]
  B --> C["Subdomínios armazenados"]
  C --> D["Fase 2: subdomain + task==nome-da-tarefa-fase-1"]
  D --> E["Módulos de portas/ativos/vulnerabilidades"]
```

### 3.4 Criar template de varredura

1. `list_plugin_modules` → lista de nomes de módulos
2. `list_plugins` (filtrável por `module`) → `hash` e `parameter` padrão de cada plugin
3. `create_scan_template`: use `modules` para mapear "módulo → array de hashes de plugins"

---

## 4. Consulta de Ativos (`list_assets` / `count_assets`)

`count_assets` usa os mesmos parâmetros `asset_type`, `search` e `filter` de `list_assets`, retornando `{ "total": N }`, correspondente a `/api/assets/common/total` na interface Web.

```json
{
  "asset_type": "subdomain",
  "search": "task==\"nome-da-tarefa\"",
  "filter": {"project": ["<ObjectID-do-projeto>"]}
}
```

**Recomendação de desempenho (vale para `list_assets` e `count_assets`):** quando houver contexto de projeto, priorize `filter.project` para restringir o escopo; em `search`, use `==` (igualdade exata) ou prefixo com `^` em campos indexados (veja [4.3](#43-expressões-de-busca-search)), evitando buscas amplas com `=` (regex) que deixam a resposta lenta. Sem contexto de projeto, o filtro não é obrigatório.

Consulte os tipos que suportam `filter.project` na tabela da seção [4.4](#44-filtragem-exata-filter).

### 4.1 Tipos de ativo (`asset_type`)

`asset`, `RootDomain`, `subdomain`, `app`, `mp`, `UrlScan`, `SensitiveResult`, `DirScanResult`, `crawler`, `vulnerability`, `PageMonitoring`, `IPAsset`, `SubdomainTakerResult`

Exemplos de aliases: `web` → `asset`, `vuln` → `vulnerability`, `ip` → `IPAsset`, `url` → `UrlScan`

### 4.2 Descrição dos parâmetros

| Parâmetro | Descrição |
| ------------------------ | --------------------------------------- |
| `pageIndex` / `pageSize` | Paginação, padrão 1 / 20 |
| `search` | Expressão de busca (veja seção seguinte) |
| `filter` | JSON de filtragem exata (veja seção seguinte) |
| `sort` | Apenas `UrlScan` e `DirScanResult` suportam ordenação por `length` |
| `sid` | Apenas `SensitiveResult`: nome da regra sensível |

`search` e `filter` **podem ser usados simultaneamente**.

### 4.3 Expressões de busca (`search`)

DSL própria (**não é SQL**):

| Operador | Significado | Índice | Exemplo |
| ---- | ---- | ---- | --------------------------- |
| `=` | Correspondência parcial (regex) | Não usa índice | `domain=example` |
| `==` | Correspondência exata (igualdade) | **Usa índice** | `port==443` |
| `!=` | Exclusão | — | `port!="80"` |
| `&&` | E lógico (AND) | — | `domain==example.com && port==443` |
| `||` | OU lógico (OR) | — | `title=admin || body=login` |

**Índices e operadores:** campos como `domain`, `ip`, `port` e `title` são indexados, mas apenas **`==` (igualdade exata)** ou **correspondência de prefixo iniciada por `^`** (ex.: `domain=^example.com`) aproveitam o índice; **`=` é convertido em regex parcial e não usa índice**, ficando lento em grandes volumes de dados.

**Campos de `search` comuns a todos os tipos:** `tag`, `task` (nome da tarefa), `rootDomain`

**`project` não pode ser usado em `search`** (fica inválido ou gera erro quando combinado com `&&`). Para filtrar por projeto, use `filter.project`.

**Campos de `search` comuns por tipo:**

| asset_type | Campos |
| -------------------- | ----------------------------------------------------------------------------------- |
| asset | domain, ip, port, service, app, title, statuscode, icon, banner, type, body, header |
| RootDomain | domain, icp, company |
| subdomain | domain, ip, type, value |
| app | name, icp, company, category, description, url, apk |
| mp | name, icp, company, category, description, url |
| UrlScan | url, input, source, resultId, type |
| SensitiveResult | url, sname, body, info, md5 |
| DirScanResult | url, statuscode, redirect, length |
| vulnerability | url, vulname, matched, request, response, level |
| crawler | url, method, body, resultId |
| PageMonitoring | url, hash, diff, response |
| IPAsset | ip, domain, port, service, webServer, app |
| SubdomainTakerResult | domain, value, type, response |

**Exemplos de `search`:**

- `domain==www.example.com && port==443` (igualdade exata, usa índice)
- `domain=^example.com` (prefixo, usa índice)
- `ip==192.168.1.1`
- `task=="nome-da-tarefa"`
- `level==high` (`vulnerability`)
- `statuscode==200` (`DirScanResult`)

Use `=` apenas quando precisar de busca parcial, como `title=admin` (não usa índice; combine com projeto ou outros filtros para reduzir o volume).

### 4.4 Filtragem exata (`filter`)

Objeto JSON: múltiplos valores na mesma chave são combinados com **OR**; chaves diferentes são combinadas com **AND**.

**Quando houver projeto definido, priorize `project`:** se o usuário ou contexto já indicar um projeto e o `asset_type` suportar `project`, inclua-o para limitar o escopo; sem essa informação, não é obrigatório.

| Chave de `filter` | Significado | Valores aceitos |
| ------------ | -------- | -------------------------------------------------------- |
| `project` | Projeto | **ObjectID**, obtido via `list_projects` / `list_projects_data` |
| `task` | Tarefa de origem | **Nome da tarefa**, obtido no campo `name` de `list_tasks` |
| `port` | Porta | Ex.: `"443"` |
| `service` | Serviço/protocolo | Ex.: `"https"` |
| `app` | Fingerprint de aplicação | Ex.: `"Nginx"` |
| `icon` | Hash do ícone | |
| `statuscode` | Código de status HTTP | Principalmente para `asset` |
| `status` | Status | Código HTTP em `UrlScan`/`DirScanResult`; status de tratamento em vulnerabilidades/achados sensíveis |
| `level` | Severidade da vulnerabilidade | critical / high / medium / low / info |
| `type` | Tipo | Ex.: tipo de registro DNS de subdomínio (`A`, `CNAME`) |
| `color` | Cor da regra sensível | `SensitiveResult` |
| `sname` | Nome da regra sensível | `SensitiveResult` |
| `tags` | Tags | |

**Chaves de `filter` disponíveis por tipo:**

| asset_type | Chaves de `filter` |
| ------------------------------------- | --------------------------------------------------------------- |
| asset | project, port, service, app, icon, statuscode, type, task, tags |
| RootDomain | project, tags |
| subdomain | project, type, task, tags |
| app / mp | project, tags |
| UrlScan | status, tags |
| DirScanResult | status, tags |
| SensitiveResult | status, color, sname, tags |
| crawler | project, task, tags |
| vulnerability | project, level, status, task, tags |
| PageMonitoring / SubdomainTakerResult | tags |
| IPAsset | project, port, service, app |

**Exemplo de `filter`:**

```json
{"project": ["<ObjectID-do-projeto>"], "port": ["443"]}
```

**Exemplo de consulta combinada:**

```json
{
  "asset_type": "asset",
  "search": "domain=^example && port==443",
  "filter": {"project": ["<ObjectID-do-projeto>"]},
  "pageIndex": 1,
  "pageSize": 10
}
```

**Observações:**

- Sempre inclua `filter.project` quando houver contexto de projeto (e o tipo suportar); sem projeto definido, é opcional
- Nunca informe o nome de exibição do projeto em `filter.project`
- Use `==` para valores conhecidos e `^` para prefixos; evite abuso de `=` em tabelas grandes
- Para status HTTP em `UrlScan`, use `filter.status`; em `DirScanResult`, pode usar `statuscode==200` em `search`
- Em `SensitiveResult`, filtre por nome de regra com `sname=nome-da-regra` em `search` ou via `filter.sname`

### 4.5 Ordenação (`sort`)

Suportado apenas em **UrlScan** e **DirScanResult**:

```json
{"length": "ascending"}
```

Outros tipos ignoram `sort` e mantêm a ordenação padrão por data/hora.

---

## 5. Nomes dos Módulos de Template de Varredura

`TargetHandler`, `SubdomainScan`, `SubdomainSecurity`, `PortScanPreparation`, `PortScan`, `PortFingerprint`, `AssetMapping`, `AssetHandle`, `URLScan`, `WebCrawler`, `URLSecurity`, `DirScan`, `VulnerabilityScan`, `PassiveScan`

---

## 6. Solução de Problemas

| Sintoma | Ação |
| --------- | -------------------------------------------------- |
| MCP sem ferramentas | Verifique a URL, a API Key e se o ScopeSentry está em execução |
| 401 / 403 | Recrie ou substitua a API Key |
| Ativos não aparecem | Confirme que `filter.project` usa o ObjectID; não coloque `project` em `search` |
| Falha ao criar template/tarefa | `template` deve ser o ObjectID do template; `node` deve conter nomes de nós online |
| Consulta muito lenta/travada | Adicione `filter.project` quando possível; troque `=` por `==` ou prefixo `^` em campos indexados; reduza `pageSize` |

---
