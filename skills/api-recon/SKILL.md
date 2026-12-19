# api-recon

## Objetivo
Mapear APIs, rotas e gatilhos de interface de alvos autorizados. Reconhecimento passivo e ativo limitado.

## Quando usar
- Durante a fase de reconhecimento de uma tarefa de pentest.
- Para descobrir endpoints expostos, parâmetros de entrada e tecnologias usadas.

## Procedimento
1. Receber o domínio/IP do alvo do contexto da tarefa.
2. Consultar registros DNS públicos (A, AAAA, CNAME, MX, TXT).
3. Verificar cabeçalhos HTTP de resposta (Server, X-Powered-By, etc.).
4. Procurar rotas comuns ( /api, /swagger, /docs, /openapi.json, /graphql ).
5. Registrar descobertas como ativos no ARTEX.
6. Não executar testes de vulnerabilidade — apenas mapeamento.

## Limites
- Somente alvos dentro do escopo da tarefa.
- Não enviar credenciais reais.
- Não realizar testes ativos de injeção ou autenticação forçada.

## Referências
- OWASP API Security Top 10
- ARTEX docs: reconhecimento passivo
