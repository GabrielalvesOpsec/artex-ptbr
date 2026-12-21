---
name: codeaudit
description: Auditoria estática de código-fonte (caixa branca) para identificação estruturada de vulnerabilidades, falhas de controle de acesso, injeções e exposição de segredos.
---

# codeaudit — Auditoria Estática de Código-Fonte

## Objetivo

Conduzir uma revisão de segurança de caixa branca (*white-box*) metódica em código-fonte fornecido pelo operador, rastreando fluxos de entrada não confiável (*sources*) até operações sensíveis (*sinks*) para identificar vulnerabilidades reais, descartar falsos positivos e propor correções concretas.

## Quando Usar

- Quando o operador fornecer um repositório, diretório local ou pacote de código-fonte para auditoria de segurança.
- Para investigar classes críticas como injeção (SQL, comando, template, LDAP), quebra de autenticação/autorização (IDOR/BOLA/BFLA), SSRF, desserialização insegura, *path traversal*, XSS, exposição de segredos e condições de corrida.
- Na validação de código-fonte durante revisão de PRs sensíveis ou complemento a achados de caixa preta.

## Procedimento

### 1. Mapeamento de arquitetura e superfície de entrada

Antes de buscar padrões soltos, entenda a pilha tecnológica, os módulos e os pontos de entrada (*entry points*):

```bash
# Inventário de linguagens, frameworks e arquivos de configuração
find <DIR_CODIGO> -maxdepth 3 -not -path '*/.git/*' -not -path '*/node_modules/*'

# Localizar rotas HTTP, controladores, handlers, middlewares e agendadores
rg -n "(router\.|app\.(get|post|put|delete|patch)|http\.Handle|@RequestMapping|@GetMapping|@app\.route|def .*view)" <DIR_CODIGO> | head -n 50
```

Identifique:
- Camada de autenticação e middlewares globais (quais rotas ficam isentas de auth?).
- Camada de autorização/RBAC/multi-tenancy (como `user_id` e `tenant_id` são validados?).
- Bibliotecas de acesso a banco, cliente HTTP, templates, upload de arquivos e execução de processos.

### 2. Análise automatizada inicial (quando disponível)

Se `semgrep`, `gosec`, `bandit` ou `gitleaks` estiverem disponíveis no ambiente, use-os como triagem inicial (sempre validando manualmente cada alerta):

```bash
# Triagem SAST multi-linguagem com Semgrep (somente leitura)
semgrep scan --config auto --severity ERROR --severity WARNING --json -o /workspace/semgrep.json <DIR_CODIGO>

# Go específico (se aplicável)
gosec -fmt=json -out=/workspace/gosec.json ./...
```

### 3. Caça direcionada de *sinks* críticos (*sink-to-source*)

Inspecione operações perigosas e rastreie de trás para frente se a entrada é controlável por usuário sem validação/sanitização adequada:

```bash
# Injeção de comando / execução de processo
rg -n "(exec\.Command|os\.system|subprocess\.(Popen|run|call)|child_process|Runtime\.getRuntime|eval\(|Function\()" <DIR_CODIGO> | head -n 40

# SQL dinâmico (concatenação / fmt.Sprintf / f-strings em queries)
rg -n "(SELECT |INSERT |UPDATE |DELETE ).*(\+|fmt\.Sprintf|\$\{|%s|f[\"'])" <DIR_CODIGO> | head -n 40

# SSRF / requisições HTTP com URL dinâmica
rg -n "(http\.(Get|Post|NewRequest)|requests\.(get|post)|fetch\(|axios\.|urllib\.request)" <DIR_CODIGO> | head -n 40

# Path traversal / escrita ou leitura de arquivo controlada
rg -n "(os\.(Open|ReadFile|WriteFile)|filepath\.Join|send_file|fs\.(readFile|writeFile)|open\()" <DIR_CODIGO> | head -n 40

# Desserialização insegura / templates / XML (XXE)
rg -n "(pickle\.loads|yaml\.load\(|ObjectInputStream|unserialize\(|render_template_string|DOMParser|etree\.fromstring)" <DIR_CODIGO> | head -n 40

# Criptografia fraca, TLS desabilitado e segredos hardcoded
rg -n "(InsecureSkipVerify|verify=False|NODE_TLS_REJECT_UNAUTHORIZED|MD5|SHA1|jwt\.ParseUnverified|-----BEGIN .* PRIVATE KEY)" <DIR_CODIGO> | head -n 40
```

### 4. Auditoria de controle de acesso e lógica de negócio (*source-to-sink*)

As falhas mais graves raramente aparecem em SAST automático. Verifique manualmente:
- **IDOR / BOLA**: endpoints que aceitam `id` na URL/body filtram pelo `owner_id` / `tenant_id` da sessão autenticada na query ao banco?
- **BFLA**: endpoints administrativos verificam explicitamente o papel/permissão no handler ou middleware (não apenas ocultam o botão no frontend)?
- **CSRF / Cookies**: rotas mutáveis autenticadas por cookie validam token CSRF ou `Origin`/`Sec-Fetch-Site`? Cookies usam `HttpOnly`, `Secure` e `SameSite`?
- **Upload e download**: validação de extensão/MIME, sanitização de nome de arquivo, prevenção de sobrescrita e armazenamento fora de raiz executável.
- **Mass Assignment**: binding direto de JSON do cliente sobre structs/modelos ORM sem lista explícita de campos permitidos.

### 5. Verificação de alcançabilidade e eliminação de falsos positivos

Para cada achado candidato, confirme no código:
1. O caminho de chamada completo entre a entrada externa e o *sink* (`arquivo:linha` de cada salto).
2. Se existe sanitização, *prepared statement*, lista de permissão ou validação intermediária que neutraliza o risco.
3. Quais pré-condições reais são necessárias (anônimo, usuário comum, administrador, configuração específica).

## Formato de Saída Estruturado

Para cada vulnerabilidade confirmada, registre no relatório/ARTEX:

- **Título e Classe (CWE)**: ex.: `Injeção de SQL em busca de relatórios (CWE-89)`.
- **Severidade**: Crítica / Alta / Média / Baixa / Informativa (com justificativa de impacto e explorabilidade).
- **Localização exata**: `caminho/do/arquivo.ext:linha` (trecho curto relevante).
- **Fluxo de dados (Source → Sink)**: origem da entrada, transformações e ponto vulnerável.
- **Cenário de impacto / PoC conceitual**: explicação clara de como a falha seria acionada (sem código destrutivo).
- **Recomendação de correção**: mudança específica em código (ex.: consulta parametrizada, validação canônica de caminho, checagem de ownership).

## Limites e Regras de Segurança

- Audite **apenas código-fonte fornecido pelo operador** ou explicitamente autorizado no escopo da tarefa.
- **Não modifique** os arquivos do projeto auditado sem solicitação explícita.
- **Não execute** código não confiável do alvo (builds arbitrários, scripts de `postinstall`, binários desconhecidos) diretamente no host.
- **Não baixe** repositórios ou dependências externas sem autorização prévia.
- Caso encontre credenciais reais no código, **mascare** o valor nos relatórios e aponte apenas arquivo, linha e tipo de segredo.

## Referências

- OWASP Code Review Guide
- CWE Top 25 Most Dangerous Software Weaknesses
- OWASP Application Security Verification Standard (ASVS)
