#!/bin/sh
# Script supervisor de inicialização do ARTEX (Linux / macOS / Docker ENTRYPOINT)
#
# Uso:
#   ./start.sh                            Execução em primeiro plano (Ctrl-C para parar)
#   nohup ./start.sh >artex.log 2>&1 &    Execução em segundo plano
#   ./start.sh -addr :9000                Repassa argumentos extras ao binário ./artex
#
# Códigos de saída tratados pelo loop supervisor:
#   0       Encerramento normal pelo usuário  -> sai do loop
#   75      Reinicialização solicitada        -> reinicia imediatamente (atualização/rollback)
#   Outros  Falha inesperada                  -> reinicia com backoff exponencial (1s -> 60s)
#
# A validação SHA256 e a troca de binário ficam no próprio Go (pacote selfupdate)
# na inicialização, mantendo este wrapper simples e confiável.
set -u

cd "$(dirname "$0")" || exit 1

detect_script_lang() {
	override=$(printf '%s' "${ARTEX_LANG:-}" | tr '[:upper:]' '[:lower:]')
	case "$override" in
		pt|pt_*|pt-*) printf 'pt-BR\n'; return 0 ;;
		zh|zh_*|zh-*) printf 'zh\n'; return 0 ;;
		en|en_*|en-*) printf 'en\n'; return 0 ;;
	esac
	tz=""
	if [ -n "${TZ:-}" ]; then
		tz=${TZ#:}
	elif [ -r /etc/timezone ]; then
		tz=$(tr -d ' \t\r\n' < /etc/timezone 2>/dev/null || true)
	fi
	if [ -z "$tz" ] && [ -L /etc/localtime ]; then
		tz=$(readlink /etc/localtime 2>/dev/null || true)
	fi
	if [ -z "$tz" ] && command -v timedatectl >/dev/null 2>&1; then
		tz=$(timedatectl show -p Timezone --value 2>/dev/null || true)
	fi
	case "$tz" in
		*zoneinfo/*) tz=${tz#*zoneinfo/} ;;
	esac
	tz_lc=$(printf '%s' "$tz" | tr '[:upper:]' '[:lower:]')
	case "$tz_lc" in
		asia/shanghai|asia/chongqing|asia/chungking|asia/harbin|asia/kashgar|asia/urumqi|\
		asia/hong_kong|asia/macau|asia/macao|asia/taipei|\
		prc|roc|hongkong|etc/gmt-8|cst-8|cst-8:*|hkt|hkt-8*)
			printf 'zh\n'
			return 0
			;;
		america/sao_paulo|america/fortaleza|america/recife|america/belem|america/manaus|\
		america/bahia|america/cuiaba|america/campo_grande|america/porto_velho|\
		america/rio_branco|america/boa_vista|america/araguaina|america/maceio|\
		america/noronha|america/santarem|america/eirunepe|brazil/*|\
		europe/lisbon|atlantic/azores|atlantic/madeira|brt|brt-*|brst|brst-*)
			printf 'pt-BR\n'
			return 0
			;;
		"")
			abbr=$(date +%Z 2>/dev/null || true)
			offset=$(date +%z 2>/dev/null || true)
			if { [ "$abbr" = "CST" ] && [ "$offset" = "+0800" ]; } || [ "$abbr" = "HKT" ]; then
				printf 'zh\n'
				return 0
			fi
			if [ "$abbr" = "BRT" ] || [ "$abbr" = "BRST" ] || [ "$abbr" = "-03" ]; then
				printf 'pt-BR\n'
				return 0
			fi
			;;
	esac
	if [ -z "${TZ:-}" ]; then
		loc=$(printf '%s' "${LC_ALL:-${LC_MESSAGES:-${LANG:-}}}" | tr '[:upper:]' '[:lower:]')
		case "$loc" in
			pt|pt_*|pt-*) printf 'pt-BR\n'; return 0 ;;
			zh|zh_*|zh-*) printf 'zh\n'; return 0 ;;
		esac
	fi
	printf 'en\n'
}

ARTEX_SCRIPT_LANG=$(detect_script_lang)
msg() {
	if [ "$ARTEX_SCRIPT_LANG" = "zh" ]; then
		printf '%s' "$1"
	elif [ "$ARTEX_SCRIPT_LANG" = "pt-BR" ] && [ "${3:-}" != "" ]; then
		printf '%s' "$3"
	else
		printf '%s' "$2"
	fi
}

BIN=./artex
[ -x "$BIN" ] || { printf '%s\n' "$(msg "[artex] 找不到可执行文件 $BIN" "[artex] Executable not found: $BIN" "[artex] Executável não encontrado: $BIN")" >&2; exit 1; }
RESTART_CODE=75
MAX_DELAY=60

child=0
stopping=0

# Repassa sinais de parada ao processo filho artex (essencial como PID 1 no Docker).
forward() {
	stopping=1
	if [ "$child" -ne 0 ]; then
		kill -TERM "$child" 2>/dev/null || true
	fi
}
trap forward INT TERM

delay=1
while :; do
	"$BIN" "$@" &
	child=$!

	# Sinais interrompem wait (>128); aguarda novamente o encerramento gracioso real.
	wait "$child"
	code=$?
	if [ "$code" -gt 128 ]; then
		wait "$child"
		code=$?
	fi
	child=0

	if [ "$stopping" -eq 1 ]; then
		printf '%s\n' "$(msg "[artex] 已停止" "[artex] Stopped" "[artex] Parado")"
		exit 0
	fi

	case "$code" in
		0)
			printf '%s\n' "$(msg "[artex] 正常退出" "[artex] Exited cleanly" "[artex] Encerrado normalmente")"
			exit 0
			;;
		"$RESTART_CODE")
			printf '%s\n' "$(msg "[artex] 请求重启（应用新版本）…" "[artex] Restart requested (applying update)..." "[artex] Reinicialização solicitada (aplicando atualização)...")"
			delay=1
			;;
		*)
			printf '%s\n' "$(msg "[artex] 异常退出 (code=$code)，${delay}s 后重启" "[artex] Exited unexpectedly (code=$code), restarting in ${delay}s" "[artex] Encerrado inesperadamente (code=$code), reiniciando em ${delay}s")" >&2
			sleep "$delay"
			delay=$((delay * 2))
			[ "$delay" -gt "$MAX_DELAY" ] && delay=$MAX_DELAY
			;;
	esac
done
