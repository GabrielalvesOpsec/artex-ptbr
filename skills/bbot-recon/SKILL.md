# bbot-recon

## Objetivo
Reconhecimento de subdomínios e superfície de ataque ampla (passivo e leve ativo).

## Quando usar
- Fase inicial de reconhecimento de um domínio alvo.
- Para descobrir subdomínios, IPs associados e serviços expostos.

## Procedimento
1. Receber o domínio raiz da tarefa.
2. Consultar fontes públicas (crt.sh, VirusTotal, DNS público).
3. Resolver subdomínios descobertos para endereços IP.
4. Identificar serviços expostos (portas comuns, banners).
5. Registrar ativos descobertos no ARTEX.
6. Não realizar varredura agressiva (nenhum scan de vulnerabilidade).

## Limites
- Somente domínios dentro do escopo da tarefa.
- Taxa de requisições limitada para não sobrecarregar fontes públicas.
- Não usar listas de palavra-chave agressivas (fuzzing pesado).

## Referências
- OWASP Reconnaissance
- ProjectDiscovery docs
