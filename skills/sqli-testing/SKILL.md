---
name: sqli-testing
description: Detecção e validação controlada de injeção de SQL (SQLi) com sqlmap.
---

# sqli-testing

## Objetivo
Detecção e validação controlada de vulnerabilidades de injeção de SQL (SQLi) usando `sqlmap`.

## Quando usar
- Quando um parâmetro GET/POST, cabeçalho ou endpoint da aplicação demonstrar indícios de SQLi (erros de banco, diferenças de resposta ou atraso temporal).
- Sempre após análise prévia manual ou via Repeater/Proxy.

## Procedimento
1. Salvar a requisição HTTP completa em `/workspace/req.txt` (sem credenciais desnecessárias fora do escopo).
2. Executar verificação inicial conservadora (`--level 1 --risk 1`):
   ```bash
   sqlmap -r /workspace/req.txt --batch --level=1 --risk=1 --dbs --threads=2
   ```
3. Caso o parâmetro específico seja conhecido, restringir com `-p <PARAMETRO>` para reduzir ruído.
4. Registrar a evidência mínima necessária (payload, tipo de SQLi, banner/versão do SGBD) no ARTEX.

## Limites
- **Nunca** extrair dados sensíveis reais de clientes/usuários em volume (`--dump-all` proibido sem autorização expressa).
- **Nunca** usar `--os-shell`, `--os-pwn` ou operações de escrita/alteração no banco de dados.
- Usar apenas em parâmetros e alvos estritamente autorizados.

## Referências
- SQLMap Official Documentation
- OWASP SQL Injection Prevention Cheat Sheet
