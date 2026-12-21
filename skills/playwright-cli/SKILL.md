---
name: playwright-cli
description: Automatize interações em navegador, teste páginas web e trabalhe com testes Playwright via playwright-cli.
allowed-tools: Bash(playwright-cli:*) Bash(npx:*) Bash(npm:*)
---

# Automação de Navegador com playwright-cli

## Início Rápido

```bash
# abrir um novo navegador
playwright-cli open
# navegar para uma página
playwright-cli goto https://playwright.dev
# interagir com a página usando refs do snapshot
playwright-cli click e15
playwright-cli type "page.click"
playwright-cli press Enter
# capturar screenshot (raramente necessário, pois o snapshot é mais comum)
playwright-cli screenshot
# fechar o navegador
playwright-cli close
```

## Comandos

### Essenciais

```bash
playwright-cli open
# abrir e navegar imediatamente
playwright-cli open https://example.com/
playwright-cli goto https://playwright.dev
playwright-cli type "consulta de busca"
playwright-cli click e3
playwright-cli dblclick e7
# --submit pressiona Enter após preencher o elemento
playwright-cli fill e5 "user@example.com" --submit
playwright-cli drag e2 e8
# soltar arquivos ou dados sobre um elemento (vindos de fora da página)
playwright-cli drop e4 --path=./image.png
playwright-cli drop e4 --data="text/plain=hello world"
playwright-cli hover e4
playwright-cli select e9 "option-value"
playwright-cli upload ./document.pdf
playwright-cli check e12
playwright-cli uncheck e12
playwright-cli snapshot
# buscar texto ou regex no snapshot, retornando nós correspondentes com contexto
playwright-cli find "Sign in"
playwright-cli find --regex "Sign (in|up)"
# envolva a regex em barras para incluir flags, ex.: /i para case-insensitive
playwright-cli find --regex "/sign (in|up)/i"
playwright-cli eval "document.title"
playwright-cli eval "el => el.textContent" e5
# obter id, class ou qualquer atributo não visível no snapshot
playwright-cli eval "el => el.id" e5
playwright-cli eval "el => el.getAttribute('data-testid')" e5
playwright-cli dialog-accept
playwright-cli dialog-accept "texto de confirmacao"
playwright-cli dialog-dismiss
playwright-cli resize 1920 1080
playwright-cli close
```

### Navegação

```bash
playwright-cli go-back
playwright-cli go-forward
playwright-cli reload
```

### Teclado

```bash
playwright-cli press Enter
playwright-cli press ArrowDown
playwright-cli keydown Shift
playwright-cli keyup Shift
```

### Mouse

```bash
playwright-cli mousemove 150 300
playwright-cli mousedown
playwright-cli mousedown right
playwright-cli mouseup
playwright-cli mouseup right
playwright-cli mousewheel 0 100
```

### Salvar Como

```bash
playwright-cli screenshot
playwright-cli screenshot e5
playwright-cli screenshot --filename=page.png
playwright-cli screenshot --hires
playwright-cli pdf --filename=page.pdf
```

### Abas

```bash
playwright-cli tab-list
playwright-cli tab-new
playwright-cli tab-new https://example.com/page
playwright-cli tab-close
playwright-cli tab-close 2
playwright-cli tab-select 0
```

### Armazenamento (Storage)

```bash
playwright-cli state-save
playwright-cli state-save auth.json
playwright-cli state-load auth.json

# Cookies
playwright-cli cookie-list
playwright-cli cookie-list --domain=example.com
playwright-cli cookie-get session_id
playwright-cli cookie-set session_id abc123
playwright-cli cookie-set session_id abc123 --domain=example.com --httpOnly --secure
playwright-cli cookie-delete session_id
playwright-cli cookie-clear

# LocalStorage
playwright-cli localstorage-list
playwright-cli localstorage-get theme
playwright-cli localstorage-set theme dark
playwright-cli localstorage-delete theme
playwright-cli localstorage-clear

# SessionStorage
playwright-cli sessionstorage-list
playwright-cli sessionstorage-get step
playwright-cli sessionstorage-set step 3
playwright-cli sessionstorage-delete step
playwright-cli sessionstorage-clear
```

### Rede

```bash
playwright-cli route "**/*.jpg" --status=404
playwright-cli route "https://api.example.com/**" --body='{"mock": true}'
playwright-cli route-list
playwright-cli unroute "**/*.jpg"
playwright-cli unroute
```

### DevTools

```bash
playwright-cli console
playwright-cli console warning
playwright-cli requests
playwright-cli request 5
playwright-cli run-code "async page => await page.context().grantPermissions(['geolocation'])"
playwright-cli run-code --filename=script.js
playwright-cli tracing-start
playwright-cli tracing-stop
playwright-cli video-start video.webm
playwright-cli video-chapter "Titulo do Capitulo" --description="Detalhes" --duration=2000
playwright-cli video-stop

# anotar cada ação subsequente (click, type, ...) com destaque do alvo e rótulo da ação
playwright-cli video-show-actions --duration=600 --position=top-right
playwright-cli video-hide-actions

# abrir painel de revisão de UI / feedback de design — o usuário anota a página e você recebe screenshot anotado, snapshot e notas
playwright-cli show --annotate

# gerar um locator Playwright para um elemento a partir da ref ou seletor
playwright-cli generate-locator e5 --raw

# exibir destaque persistente sobre um elemento, opcionalmente com estilo customizado
playwright-cli highlight e5
playwright-cli highlight e5 --style="outline: 3px dashed red"
# ocultar o destaque de um elemento específico ou todos os destaques da página
playwright-cli highlight e5 --hide
playwright-cli highlight --hide
```

## Saída Bruta (`--raw`)

A opção global `--raw` remove status da página, código gerado e seções de snapshot da saída, retornando apenas o valor do resultado. Use-a para encadear comandos via pipe com outras ferramentas. Comandos sem retorno não imprimem nada.

```bash
playwright-cli --raw eval "JSON.stringify(performance.timing)" | jq '.loadEventEnd - .navigationStart'
playwright-cli --raw eval "JSON.stringify([...document.querySelectorAll('a')].map(a => a.href))" > links.json
playwright-cli --raw snapshot > before.yml
playwright-cli click e5
playwright-cli --raw snapshot > after.yml
diff before.yml after.yml
TOKEN=$(playwright-cli --raw cookie-get session_id)
playwright-cli --raw localstorage-get theme
```

Para saída estruturada envolvendo toda resposta em JSON, passe `--json`:

```bash
playwright-cli list --json
```

## Parâmetros de Abertura (`open` / `attach`)

```bash
# Usar navegador específico ao criar a sessão
playwright-cli open --browser=chrome
playwright-cli open --browser=firefox
playwright-cli open --browser=webkit
playwright-cli open --browser=msedge

# Emular um dispositivo móvel genérico (Pixel 10 no Chromium, iPhone 17 no WebKit).
# Prefira quando o layout mobile for aceitável: páginas mobile costumam ser mais leves,
# gerando snapshots menores e mais econômicos.
playwright-cli open --mobile
playwright-cli open --device="iPhone 15"

# Usar perfil persistente (por padrão o perfil fica em memória)
playwright-cli open --persistent
# Usar perfil persistente com diretório personalizado
playwright-cli open --profile=/caminho/para/perfil

# Conectar ao navegador via Playwright Extension
playwright-cli attach --extension=chrome

# Conectar a um Chrome ou Edge já em execução pelo nome do canal
playwright-cli attach --cdp=chrome
playwright-cli attach --cdp=msedge

# Conectar a um navegador em execução via endpoint CDP
playwright-cli attach --cdp=http://localhost:9222

# Iniciar com arquivo de configuração
playwright-cli open --config=my-config.json

# Fechar o navegador
playwright-cli close
# Desconectar de um navegador anexado (mantém o navegador externo em execução)
playwright-cli -s=msedge detach
# Remover dados de usuário da sessão padrão
playwright-cli delete-data
```

## URLs com `&` no Windows

No Windows, `cmd.exe` e PowerShell interpretam `&` como separador de comandos, truncando URLs com múltiplos parâmetros de query antes de `playwright-cli` executar. Escape `&` com `^&` no `cmd.exe` ou use `--%` no PowerShell:

```batch
playwright-cli goto "https://example.com/?a=1^&b=2"
```

```powershell
playwright-cli --% goto "https://example.com/?a=1&b=2"
```

## Snapshots

Após cada comando, `playwright-cli` fornece um snapshot do estado atual do navegador.

```bash
> playwright-cli goto https://example.com
### Page
- Page URL: https://example.com/
- Page Title: Example Domain
### Snapshot
[Snapshot](.playwright-cli/page-2026-02-14T19-22-42-679Z.yml)
```

Você também pode capturar um snapshot sob demanda com o comando `playwright-cli snapshot`. Todas as opções abaixo podem ser combinadas conforme necessário.

```bash
# padrão — salva em arquivo com nome baseado em timestamp
playwright-cli snapshot

# salvar em arquivo nomeado (use quando o snapshot fizer parte do resultado do fluxo)
playwright-cli snapshot --filename=after-click.yaml

# capturar snapshot de um elemento específico em vez da página inteira
playwright-cli snapshot "#main"

# limitar profundidade do snapshot para eficiência e capturar snapshot parcial depois
playwright-cli snapshot --depth=4
playwright-cli snapshot e34

# incluir a bounding box de cada elemento no formato [box=x,y,width,height]
playwright-cli snapshot --boxes

# pesquisar em um snapshot grande sem capturá-lo por inteiro — retorna nós correspondentes
# com 3 linhas de contexto ao redor de cada ocorrência (como grep -C)
playwright-cli find "Add to cart"
playwright-cli find --regex "\\$[0-9]+\\.[0-9]{2}"
```

## Seleção de Elementos

Por padrão, use as referências (`refs`) retornadas pelo snapshot para interagir com os elementos da página.

```bash
# obter snapshot com refs
playwright-cli snapshot

# interagir usando uma ref
playwright-cli click e15
```

Também é possível utilizar seletores CSS ou locators do Playwright.

```bash
# seletor CSS
playwright-cli click "#main > button.submit"

# locator por role
playwright-cli click "getByRole('button', { name: 'Submit' })"

# locator por test id
playwright-cli click "getByTestId('submit-button')"
```

## Sessões de Navegador

```bash
# criar nova sessão nomeada "mysession" com perfil persistente
playwright-cli -s=mysession open example.com --persistent
# o mesmo especificando manualmente o diretório do perfil (use quando solicitado explicitamente)
playwright-cli -s=mysession open example.com --profile=/caminho/para/perfil
playwright-cli -s=mysession click e6
playwright-cli -s=mysession close  # encerrar navegador nomeado
playwright-cli -s=mysession delete-data  # apagar dados de usuário da sessão persistente

playwright-cli list
# Fechar todos os navegadores
playwright-cli close-all
# Encerrar à força todos os processos de navegador
playwright-cli kill-all
```

## Instalação

Se o comando global `playwright-cli` não estiver disponível, tente a versão local via `npx playwright cli`:

```bash
npx --no-install playwright --version
```

Quando a versão local estiver disponível, utilize `npx playwright cli` em todos os comandos. Caso contrário, instale `playwright-cli` globalmente:

```bash
npm install -g @playwright/cli@latest
```

## Exemplo: Submissão de Formulário

```bash
playwright-cli open https://example.com/form
playwright-cli snapshot

playwright-cli fill e1 "user@example.com"
playwright-cli fill e2 "password123"
playwright-cli click e3
playwright-cli snapshot
playwright-cli close
```

## Exemplo: Fluxo com Múltiplas Abas

```bash
playwright-cli open https://example.com
playwright-cli tab-new https://example.com/other
playwright-cli tab-list
playwright-cli tab-select 0
playwright-cli snapshot
playwright-cli close
```

## Exemplo: Depuração com DevTools

```bash
playwright-cli open https://example.com
playwright-cli click e4
playwright-cli fill e7 "test"
playwright-cli console
playwright-cli requests
playwright-cli close
```

```bash
playwright-cli open https://example.com
playwright-cli tracing-start
playwright-cli click e4
playwright-cli fill e7 "test"
playwright-cli tracing-stop
playwright-cli close
```

## Exemplo: Sessão Interativa

Solicite ao usuário uma revisão de UI ou feedback de design. O usuário desenha caixas na página ao vivo e escreve comentários; você recebe o screenshot anotado, o snapshot da região marcada e as notas. Use sempre que o usuário pedir revisão visual, feedback de interface ou esclarecimentos sobre a página:

```bash
playwright-cli open https://example.com
playwright-cli show --annotate
```

## Tarefas Específicas (Referências)

* **Execução e depuração de testes Playwright**: [references/playwright-tests.md](references/playwright-tests.md)
* **Mock de requisições de rede**: [references/request-mocking.md](references/request-mocking.md)
* **Execução de código Playwright customizado**: [references/running-code.md](references/running-code.md)
* **Gerenciamento de sessões de navegador**: [references/session-management.md](references/session-management.md)
* **Estado de armazenamento (cookies, localStorage)**: [references/storage-state.md](references/storage-state.md)
* **Geração de testes (plan / generate / heal)**: [references/test-generation.md](references/test-generation.md)
* **Tracing de execução**: [references/tracing.md](references/tracing.md)
* **Gravação de vídeo**: [references/video-recording.md](references/video-recording.md)
* **Inspeção de atributos de elementos**: [references/element-attributes.md](references/element-attributes.md)

## Limites e Uso Seguro

- Utilize apenas contra domínios e aplicações explicitamente autorizados no escopo da tarefa.
- Não salve credenciais reais ou sessões sensíveis (`state-save`) em diretórios compartilhados ou fora do workspace da tarefa.
- Encerre sempre as sessões de navegador (`playwright-cli close` / `close-all`) ao finalizar para não deixar processos Chromium órfãos.
