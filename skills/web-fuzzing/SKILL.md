---
name: web-fuzzing
description: Descoberta de diretórios, rotas ocultas, arquivos e parâmetros HTTP com ffuf/feroxbuster.
---

# web-fuzzing

## Objetivo
Descoberta de diretórios, rotas ocultas, arquivos de backup e parâmetros HTTP usando `ffuf` ou `feroxbuster`.

## Quando usar
- Durante o mapeamento de aplicações web e APIs já confirmadas no escopo.
- Para encontrar endpoints não linkados, arquivos sensíveis (`.env`, `.git`, backups) ou parâmetros ocultos.

## Procedimento
1. Verificar o código de status/tamanho de uma rota inexistente para calibrar filtros de falsos positivos (`-fc`, `-fs`, `-fw`).
2. Descoberta de diretórios e arquivos com `ffuf`:
   ```bash
   ffuf -u https://<ALVO>/FUZZ -w /usr/share/wordlists/dirb/common.txt -mc 200,204,301,302,307,401,403 -t 20 -rate 50 -o /workspace/ffuf_dirs.json -of json
   ```
3. Para busca de arquivos com extensões específicas (conforme a stack do alvo):
   ```bash
   ffuf -u https://<ALVO>/FUZZ -w /usr/share/wordlists/dirb/common.txt -e .php,.bak,.zip,.env,.json,.yml -t 15 -rate 40
   ```
4. Registrar endpoints interessantes (painéis administrativos, APIs, arquivos de configuração) no ARTEX para análise manual/aprofundada.

## Limites
- Sempre limitar concorrência (`-t`) e taxa (`-rate`) para evitar impacto em disponibilidade.
- Não fazer fuzzing agressivo de autenticação (força bruta de senha) sem autorização explícita.
- Interromper imediatamente se o alvo apresentar instabilidade ou bloqueio WAF severo.

## Referências
- SecLists / FFUF Documentation
- OWASP WSTG — Configuration and Deployment Management Testing
