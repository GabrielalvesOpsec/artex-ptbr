---
name: nuclei-scan
description: Varredura direcionada de vulnerabilidades conhecidas, configurações incorretas e exposições com Nuclei sob controle de taxa.
---

# nuclei-scan — Varredura Direcionada com Nuclei

## Objetivo

Executar verificações direcionadas de configurações incorretas, exposições acidentais e CVEs conhecidas em alvos autorizados utilizando templates selecionados do `nuclei`, sempre seguidas de validação manual para eliminar falsos positivos.

## Quando Usar

- Após inventariar URLs, portas HTTP/HTTPS e tecnologias com `bbot-recon` ou `nmap-recon`.
- Para checagem rápida e padronizada de painéis expostos, cabeçalhos/configurações inseguras e CVEs correspondentes à pilha tecnológica identificada.

## Procedimento

1. Atualizar os templates oficiais (quando houver acesso à rede autorizado):

```bash
nuclei -update-templates
```

2. Filtrar os templates de acordo com a stack identificada (evitando varredura indiscriminada) e gravar saída estruturada em JSONL:

```bash
nuclei -u <URL_ALVO> \
  -tags cve,misconfig,exposure \
  -severity low,medium,high,critical \
  -rl 30 -c 10 -timeout 10 \
  -jsonl -o /workspace/nuclei_findings.jsonl
```

3. Para listas de URLs consolidadas de um reconhecimento prévio (excluindo templates intrusivos ou de negação de serviço):

```bash
nuclei -l /workspace/urls.txt \
  -tags cve,misconfig,exposure,panel \
  -etags dos,fuzz,intrusive,brute-force \
  -severity medium,high,critical \
  -rl 30 -c 10 \
  -jsonl -o /workspace/nuclei_batch.jsonl
```

4. **Validação manual obrigatória**: revisar cada alerta retornado no arquivo JSONL reproduzindo a requisição HTTP de forma segura (somente leitura) para confirmar evidência real antes de registrar como achado no ARTEX.

## Limites e Regras de Segurança

- Limitar estritamente taxa (`-rl`) e concorrência (`-c`) para não sobrecarregar o alvo nem acionar indisponibilidade.
- Sempre excluir categorias destrutivas ou ruidosas (`-etags dos,intrusive,brute-force`).
- Nunca registrar saída bruta do scanner como vulnerabilidade confirmada sem evidência verificada (requisição/resposta reproduzível).

## Referências

- Documentação oficial do ProjectDiscovery Nuclei
- OWASP Top 10
