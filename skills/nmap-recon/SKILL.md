---
name: nmap-recon
description: Descoberta de hosts, portas abertas, serviços, banners e versões com Nmap dentro de escopo autorizado.
---

# nmap-recon — Descoberta de Portas e Serviços com Nmap

## Objetivo

Mapear hosts ativos, portas TCP/UDP abertas, serviços, versões e banners utilizando `nmap` com scripts seguros de enumeração para orientar as etapas seguintes da avaliação.

## Quando Usar

- Após confirmar IPs, faixas CIDR ou subdomínios pertencentes ao escopo autorizado da tarefa.
- Antes de executar ferramentas de camada de aplicação (`httpx`, `nuclei`, `api-recon`) para saber exatamente quais serviços estão expostos.

## Procedimento

1. Confirmar que todos os alvos (IP/CIDR/hostname) pertencem ao escopo autorizado e respeitam eventuais exclusões.
2. Executar varredura inicial das portas mais comuns com detecção de serviço e scripts padrão seguros:

```bash
nmap -sV -sC -T3 --top-ports 1000 --max-rate 300 \
  -oA /workspace/nmap_top1000 <ALVO>
```

3. Quando autorizado e necessário cobrir portas não padronizadas, expandir para todas as portas TCP em duas etapas (descoberta de portas seguida de `-sV` apenas nas portas abertas):

```bash
nmap -p- -T3 --max-rate 500 -oG /workspace/nmap_all_tcp.gnmap <ALVO>
nmap -sV -sC -T3 -p <PORTAS_ABERTAS> -oA /workspace/nmap_services <ALVO>
```

4. Para serviços UDP críticos (DNS, SNMP, NTP, QUIC/HTTP3) quando aplicável ao escopo, usar lista enxuta e taxa controlada:

```bash
nmap -sU --top-ports 20 -T3 --max-rate 100 -oN /workspace/nmap_top20_udp.txt <ALVO>
```

5. Consolidar e registrar no ARTEX (`insert_assets` quando disponível) os hosts, portas, protocolos, produtos e versões descobertos, encadeando portas HTTP/HTTPS com `httpx` ou análise web.

## Formato de Saída Esperado

| Host / IP | Porta / Proto | Estado | Serviço | Versão / Banner | Observações |
|---|---|---|---|---|---|
| `exemplo.com` | `443/tcp` | `open` | `https` | `nginx 1.24` | Encaminhar para inventário web |

## Limites e Regras de Segurança

- Somente alvos explicitamente autorizados no escopo da tarefa.
- Evitar scripts intrusivos (`dos`, `exploit`, `brute`, `intrusive`) sem autorização expressa por escrito.
- Manter taxa controlada (`-T3` e `--max-rate`) para preservar a estabilidade dos serviços e firewalls/IDS do alvo.

## Referências

- Nmap Reference Guide
- OWASP Web Security Testing Guide — Information Gathering
