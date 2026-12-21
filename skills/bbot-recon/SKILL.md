---
name: bbot-recon
description: Reconhecimento amplo de subdomínios, registros DNS, IPs e superfície de ataque externa com BBOT e ferramentas passivas/leves dentro de escopo autorizado.
---

# bbot-recon — Reconhecimento de Subdomínios e Superfície de Ataque

## Objetivo

Mapear a superfície de ataque externa de um ou mais domínios autorizados de forma progressiva — priorizando coleta **passiva** e validação **ativa leve** — para descobrir subdomínios, registros DNS (A, AAAA, CNAME, MX, TXT, NS), endereços IP, ASNs, serviços HTTP/HTTPS vivos e possíveis indícios de *subdomain takeover* (CNAMEs pendentes), sem varredura intrusiva de vulnerabilidades.

## Quando Usar

- Na fase inicial de reconhecimento de um programa de Bug Bounty, VDP ou pentest externo com escopo definido.
- Quando for necessário consolidar o inventário de subdomínios e hosts ativos antes de executar `nmap-recon`, `api-recon` ou `nuclei-scan`.
- Para identificar ambientes paralelos (staging, dev, UAT, APIs, painéis) e registros DNS órfãos dentro do domínio autorizado.

## Pré-requisitos e Verificação de Escopo

Antes de disparar qualquer consulta:

1. Confirme os domínios raiz autorizados e a lista explícita de exclusões (out-of-scope).
2. Crie um diretório de trabalho isolado na sessão (ex.: `/workspace/recon_bbot/`).
3. Verifique quais binários estão disponíveis no ambiente (`command -v bbot subfinder dnsx httpx dig`).

## Procedimento

### 1. Coleta passiva com BBOT (preferencial)

Execute o `bbot` inicialmente apenas com módulos passivos para não enviar tráfego direto aos servidores do alvo:

```bash
bbot -t <DOMINIO_ALVO> \
  -p subdomain-enum \
  --flags passive \
  --strict-scope \
  -o /workspace/recon_bbot \
  -n passivo \
  -y
```

Caso existam domínios ou subdomínios explicitamente fora de escopo, informe `--blacklist /workspace/out_of_scope.txt`.

Se `bbot` não estiver instalado no ambiente, utilize o fluxo equivalente com ferramentas leves:

```bash
subfinder -d <DOMINIO_ALVO> -silent -o /workspace/recon_bbot/subs_subfinder.txt
curl -s "https://crt.sh/?q=%25.<DOMINIO_ALVO>&output=json" \
  | jq -r '.[].name_value' | tr '\n' '\n' | sed 's/^\*\.//' \
  | sort -u > /workspace/recon_bbot/subs_crtsh.txt
cat /workspace/recon_bbot/subs_*.txt | sort -u > /workspace/recon_bbot/subdomains_raw.txt
```

### 2. Expansão controlada (ativo leve, quando autorizado)

Somente se o escopo permitir consultas DNS ativas e sondagem HTTP leve:

```bash
bbot -t <DOMINIO_ALVO> \
  -p subdomain-enum \
  --strict-scope \
  -c dns_threads=20 web.http_max_redirects=3 \
  -o /workspace/recon_bbot \
  -n ativo_leve \
  -y
```

### 3. Resolução DNS e detecção de CNAMEs pendentes

Resolva todos os subdomínios deduplicados capturando registros `A`, `AAAA` e `CNAME`:

```bash
dnsx -l /workspace/recon_bbot/subdomains_raw.txt \
  -a -aaaa -cname -resp -silent \
  -rl 50 \
  -o /workspace/recon_bbot/dns_resolved.txt
```

Inspecione CNAMEs apontando para provedores externos (AWS S3/ElasticBeanstalk/CloudFront, Azure, GitHub Pages, Fastly, Heroku, Zendesk etc.) que retornem `NXDOMAIN` ou erro de recurso não provisionado — registre apenas como observação/indício técnico (sem reivindicar recursos de terceiros).

### 4. Sondagem HTTP/HTTPS leve

Identifique serviços web ativos, títulos, códigos de status, redirecionamentos e tecnologias com taxa controlada:

```bash
httpx -l /workspace/recon_bbot/subdomains_resolved.txt \
  -status-code -title -tech-detect -server -location -ip -cname \
  -rl 20 -threads 10 -timeout 10 \
  -json -o /workspace/recon_bbot/httpx_live.jsonl
```

### 5. Consolidação e registro de ativos no ARTEX

Agrupe e entregue a saída estruturada com:

- Total de subdomínios únicos descobertos vs. resolvidos vs. serviços web ativos.
- Separação por categoria (produção, APIs, autenticação/SSO, staging/homologação, infraestrutura/CDN).
- Lista de IPs/ASNs associados e CNAMEs relevantes.
- Persistência dos domínios, subdomínios, IPs e serviços HTTP/HTTPS na base de ativos do ARTEX (via `insert_assets` quando disponível), sem omitir escopo nem misturar terceiros fora de escopo.

## Formato de Saída Esperado

| Campo | Descrição |
|---|---|
| `subdominio` | FQDN completo dentro do escopo |
| `dns` | Registros `A`/`AAAA`/`CNAME` resolvidos |
| `http_status` | Código HTTP e destino de redirecionamento (se houver) |
| `titulo_stack` | Título da página, servidor e tecnologias detectadas |
| `prioridade` | Alta (APIs/auth/admin/staging), Média (apps web), Baixa (estáticos/redirects) |

## Limites e Regras de Segurança

- **Estritamente dentro do escopo**: use `--strict-scope` e valide cada domínio descoberto contra a política do alvo antes de sondá-lo.
- **Sem força bruta agressiva**: não use wordlists massivas de DNS nem módulos intrusivos de exploração (`nuclei` agressivo, fuzzing pesado ou brute force) nesta etapa.
- **Controle de taxa**: mantenha taxas conservadoras (`-rl 20` a `50` em DNS/HTTP) para não degradar o alvo nem acionar bloqueios em WAF/CDN ou APIs públicas.
- **Não reivindicar recursos externos**: caso identifique possível *subdomain takeover*, colete apenas evidências de leitura (`dig`, `curl` read-only) e reporte ao responsável.

## Referências

- Documentação oficial do BBOT (Black Lantern Security)
- ProjectDiscovery (`subfinder`, `dnsx`, `httpx`)
- OWASP Web Security Testing Guide — Information Gathering
