---
name: secret-scan
description: Detecção de segredos, chaves de API, tokens e credenciais expostas com gitleaks e trufflehog.
---

# secret-scan

## Objetivo
Detecção de segredos, chaves de API, tokens, certificados e credenciais expostas em repositórios Git, arquivos locais ou artefatos baixados.

## Quando usar
- Em auditorias de código-fonte, análise de histórico Git ou revisão de backups/artefatos coletados dentro do escopo.
- Antes de publicar relatórios ou commits para evitar vazamento acidental de credenciais.

## Procedimento
1. Com `gitleaks` em um repositório local:
   ```bash
   gitleaks detect --source /workspace/repo --report-format json --report-path /workspace/gitleaks.json
   ```
2. Com `trufflehog` em diretório ou histórico Git (use `--no-verification` por padrão para não disparar requisições a serviços externos sem autorização):
   ```bash
   trufflehog filesystem /workspace/repo --no-verification --json > /workspace/trufflehog.json
   ```
3. Revisar cada achado para descartar placeholders/exemplos e confirmar se o segredo é real.
4. Ao registrar no ARTEX, **mascarar** parte do valor do segredo e informar apenas o local (arquivo/linha/commit), tipo e impacto.

## Limites
- Não usar credenciais encontradas para acessar sistemas fora do escopo autorizado.
- Nunca exibir ou armazenar chaves privadas completas em relatórios finais.

## Referências
- Gitleaks Documentation
- TruffleHog Documentation
- OWASP Secrets Management Cheat Sheet
