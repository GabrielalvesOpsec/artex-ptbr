# codeaudit

## Objetivo
Revisão de caixa branca de código-fonte fornecido pelo operador.

## Quando usar
- Quando o operador fornece código-fonte para revisão de segurança.
- Para identificar vulneráveis de injeção, deserialização, controles de acesso quebrados, etc.

## Procedimento
1. Receber os arquivos de código-fonte via workspace ou upload.
2. Ler e identificar pontos de entrada (controllers, rotas, handlers).
3. Proporcionar padrões perigosos (eval, exec, SQL dinâmico, deserialização não confiável).
4. Gerar um relatório com localização (arquivo:linha), risco e sugestão de correção.
5. Não modificar o código do alvo sem autorização explícita.

## Limites
- Somente código fornecido pelo operador.
- Não baixar código de repositórios públicos sem aprovação.
- Não executar o código do alvo no ambiente do ARTEX.

## Referências
- OWASP Code Review Guide
- CWE/SANS Top 25
