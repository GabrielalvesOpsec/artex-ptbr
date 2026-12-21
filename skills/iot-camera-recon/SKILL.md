---
name: iot-camera-recon
description: Descoberta e auditoria segura de câmeras IP e serviços RTSP, ONVIF e HTTP dentro de escopo autorizado.
---

# iot-camera-recon — Inventário e Auditoria Defensiva de Câmeras IP

## Objetivo

Realizar inventário e auditoria de configuração de câmeras IP e gravadores (DVR/NVR) em redes corporativas autorizadas, identificando portas e interfaces **RTSP**, **ONVIF** e **HTTP/HTTPS** com controle rigoroso de taxa e sem impacto operacional.

## Quando Usar

- Após confirmação explícita de que os IPs/sub-redes de dispositivos IoT/CFTV fazem parte do escopo autorizado.
- Durante inventário de superfície de ataque interna ou avaliação defensiva de segmentação e endurecimento de câmeras e interfaces de gerenciamento.

## Procedimento

1. Confirmar autorização explícita, janela de execução e escopo exato (IP/CIDR) antes de iniciar qualquer sondagem.
2. Mapear portas típicas de câmeras IP, RTSP, ONVIF e painéis web com taxa moderada:

```bash
nmap -sV -T3 -p 80,443,554,8000,8080,8443,8554,37777,3702 \
  --max-rate 100 -oN /workspace/iot_cam_ports.txt <ALVO>
```

3. Identificar serviços HTTP/HTTPS e cabeçalhos de gerenciamento sem varredura agressiva:

```bash
httpx -l /workspace/cam_urls.txt -status-code -title -tech-detect -server \
  -rl 10 -o /workspace/cam_http.txt
```

4. Verificar banners e métodos **RTSP** de forma não intrusiva (apenas `OPTIONS`/`DESCRIBE` em leitura, sem tentativa de credenciais):

```bash
nmap -sV -T3 -p 554,8554 --script rtsp-methods \
  -oN /workspace/rtsp_check.txt <ALVO>
```

5. Avaliar se endpoints de metadados **ONVIF** (ex.: `/onvif/device_service`) exigem autenticação adequada, registrando apenas o código de status HTTP (`200`, `401`, `403`):

```bash
curl -sk -m 5 -X POST "http://<ALVO>/onvif/device_service" \
  -H "Content-Type: application/soap+xml; charset=utf-8" \
  -o /dev/null -w "%{http_code}\n"
```

6. Consolidar no ARTEX o inventário de dispositivos (IP, porta, fabricante/modelo visível no banner, exigência de autenticação, versão de firmware reportada) e recomendar correções defensivas (segmentação em VLAN dedicada, desabilitar serviços não utilizados, atualização de firmware, bloqueio de acesso anônimo e uso de HTTPS/RTSPS).

## Limites e Regras de Segurança

- Somente em ativos e sub-redes com **autorização explícita** documentada no escopo da tarefa.
- Manter **limites de taxa conservadores** (`-T3`, `--max-rate 100`, `-rl 10`) — dispositivos embarcados podem travar ou reiniciar com tráfego elevado.
- Não testar senhas em massa (força bruta), não executar testes de indisponibilidade (DoS) nem ações destrutivas.
- Não armazenar, distribuir ou expor imagens/vídeos privados em relatórios; registre apenas metadados técnicos mínimos como evidência.

## Referências

- OWASP Internet of Things (IoT) Top 10
- ONVIF Core Specification
- RFC 7826 (RTSP 2.0)
- Documentação Nmap NSE (`rtsp-methods`)
