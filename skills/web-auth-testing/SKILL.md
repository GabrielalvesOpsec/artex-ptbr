---
name: web-auth-testing
description: Auditoria segura de autenticação, tokens JWT, gerenciamento de sessões e controle de acesso em aplicações web.
---

# web-auth-testing

## Objetivo
Avaliar de forma segura e metódica os mecanismos de **autenticação**, emissão/validação de **JWT**, gerenciamento de **sessões/cookies** e **controle de acesso** (vertical e horizontal) em aplicações web autorizadas, sem força bruta agressiva.

## Quando usar
- Durante testes de segurança em aplicações web e APIs com escopo autorizado que possuam login, áreas autenticadas, tokens ou múltiplos perfis de usuário.
- Ao revisar achados relacionados a sessão expirada, escalonamento de privilégio, IDOR/BOLA ou configuração insegura de cookies/JWT.

## Procedimento
1. Confirmar o escopo autorizado, as contas de teste fornecidas e a taxa máxima permitida antes de enviar requisições.
2. Mapear os fluxos de autenticação e sessão (login, logout, renovação de token, recuperação de senha, MFA) observando cabeçalhos e cookies:
   - Verificar atributos `Secure`, `HttpOnly`, `SameSite` e escopo (`Domain`/`Path`) nos cookies de sessão.
   - Checar se o logout realmente invalida a sessão/token no servidor (não apenas remove no navegador).
3. Auditar tokens **JWT** recebidos por contas de teste (sem alterar dados de terceiros):
   - Inspecionar cabeçalho e payload localmente (algoritmo, `exp`, `iat`, `aud`, `iss`, presença indevida de dados sensíveis).
   - Validar se o servidor rejeita tokens expirados, com assinatura ausente (`alg: none`) ou com assinatura alterada em 1 único teste controlado por caso.
4. Testar **controle de acesso** usando duas contas de teste distintas (ex.: Usuário A e Usuário B, ou Usuário comum e Administrador):
   - Confirmar se a aplicação bloqueia acesso horizontal (IDOR/BOLA) ao trocar apenas o identificador do recurso pertencente à outra conta de teste.
   - Confirmar se endpoints administrativos rejeitam requisições feitas com o token de menor privilégio (BFLA / escalonamento vertical).
5. Verificar comportamentos de proteção contra abuso **sem força bruta agressiva**:
   - Enviar poucas requisições inválidas controladas (ex.: 3 a 5 tentativas) para verificar mensagens genéricas de erro (evitar enumeração de usuários), cabeçalhos de rate limit e políticas de bloqueio/MFA.
6. Registrar cada achado no ARTEX com evidência mínima reproduzível (endpoint, método, papel da conta de teste, código HTTP esperado vs. obtido) e recomendações de remediação.

## Limites
- Nunca executar força bruta agressiva, credential stuffing ou password spraying sem autorização específica e por escrito.
- Utilizar apenas **contas de teste autorizadas**; nunca acessar, modificar ou extrair dados de usuários reais.
- Respeitar limites de taxa para evitar bloqueio de contas legítimas ou indisponibilidade do serviço.
- Mascarar tokens, cookies de sessão e credenciais ao registrar evidências e relatórios.

## Referências
- OWASP Web Security Testing Guide (Authentication & Authorization Testing)
- OWASP API Security Top 10 (Broken Object Level / Function Level Authorization)
- RFC 7519 (JSON Web Token)
- OWASP Session Management Cheat Sheet
