# playwright-cli

## Objetivo
Automação de navegador e teste de páginas para sites dentro do escopo.

## Quando usar
- Para interagir com páginas web alvo (preenchimento de formulários, navegação, capturas de tela).
- Para verificar comportamento de cliente-side (JavaScript, redirecionamentos).

## Procedimento
1. Receber a URL do alvo da tarefa.
2. Iniciar navegador headless (Chromium/Firefox via Playwright).
3. Navegar para a URL e capturar:
   - Título da página
   - Formulários e campos de entrada
   - Links externos e internos
   - Captura de tela (screenshot)
4. Registrar evidências no workspace da tarefa.
5. Não executar interações que modifiquem dados do alvo (sem POST, sem login forçado).

## Limites
- Somente sites dentro do escopo da tarefa.
- Não realizar login automático com credenciais reais.
- Não realizar testes de automação que possam causar negação de serviço.

## Referências
- Playwright docs
- OWASP Testing Guide (client-side)
