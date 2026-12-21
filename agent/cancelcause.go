package agent

import (
	"context"
	"errors"
	"fmt"
)

// AbortCause names why an agent run's context was cancelled. Every cancellation
// site should attach one so the activity trace can report the real initiator.
type AbortCause struct {
	Code  string
	Short string
	Text  string
}

func (c *AbortCause) Error() string { return c.Text }

func cause(code, short, text string) *AbortCause {
	return &AbortCause{Code: code, Short: short, Text: text}
}

// Causef builds a cause that includes runtime-specific detail.
func Causef(code, short, format string, args ...any) *AbortCause {
	return &AbortCause{Code: code, Short: short, Text: fmt.Sprintf(format, args...)}
}

var (
	// Task-level execution context.
	AbortPausedBySchedule = cause("paused_by_schedule", "Janela agendada encerrada", "A tarefa será retomada na próxima janela agendada; a execução atual foi interrompida")
	AbortPausedByProxy    = cause("paused_by_proxy", "Proxy global indisponível", "Falha na conexão com o proxy de saída global; a tarefa foi pausada e retomará automaticamente quando o proxy voltar")
	AbortPausedByUser     = cause("paused_by_user", "Tarefa pausada pelo usuário",
		"O usuário pausou a tarefa pela interface de controle (POST /api/tasks/{id}/control, action=pause). A execução atual do Planejador/Worker foi cancelada; intenções em andamento retornam ao estado open na fronteira para reexecução ao retomar")
	AbortPausedByOrchestrator = cause("paused_by_orchestrator", "Tarefa pausada pelo orquestrador",
		"O agente orquestrador chamou a ferramenta pause_task para pausar esta tarefa. A execução atual do Planejador/Worker foi cancelada; intenções em andamento retornam para open na fronteira")
	AbortTaskDeleted = cause("task_deleted", "Tarefa excluída",
		"A tarefa está sendo excluída (DELETE /api/tasks/{id}); a barreira de exclusão cancelou Planejador, Workers e Agente Principal em execução e os resultados desta rodada serão descartados")
	AbortPausedOnReload = cause("paused_on_reload", "Pausa restaurada na inicialização",
		"Na inicialização do backend, o estado pausado persistido no banco foi restaurado. A execução atual foi cancelada; normalmente nenhum agente está ativo durante a restauração")
	AbortGoalMet = cause("goal_met", "Planejador concluiu os objetivos",
		"O Planejador confirmou que os objetivos da tarefa foram atingidos, marcou a tarefa como done e cancelou os Workers restantes; essas intenções ficam marcadas como stopped, não como falha")
	AbortNoResultStop = cause("no_result_stop", "Tempo esgotado no stop sem resultados",
		"A tarefa atingiu o ponto de verificação sem atingir a quantidade/severidade mínima de achados e excedeu o prazo de 90s de encerramento gracioso, sendo cancelada à força; intenções ficam como exhausted, preservando fatos e ativos já gravados")
	AbortSettleDrainTimeout = cause("settle_drain_timeout", "Tempo de encerramento esgotado",
		"Após o timeout da tarefa, o prazo de 90s para encerramento gracioso dos Workers expirou, acionando cancelamento forçado; as intenções ficam como exhausted e todos os fatos/ativos já gravados são preservados")

	// Per-work context.
	AbortKilledByPlanner = cause("killed_by_planner", "Planejador encerrou esta intenção",
		"O Planejador chamou kill_work para encerrar ativamente esta intenção, geralmente por desvio de direção ou falta de valor adicional; a intenção fica como stopped e não será retomada automaticamente")
	AbortWorkPausedByUser = cause("work_paused_by_user", "Usuário pausou esta intenção",
		"O usuário pausou um Worker em execução. A chamada atual foi cancelada e a intenção mudou para paused; fatos, achados e atividades já registrados permanecem intactos para reexecução ao retomar")
	AbortWorkCancelledByUser = cause("work_cancelled_by_user", "Usuário excluiu esta intenção",
		"O usuário excluiu um Worker em execução. A chamada foi cancelada e, após o encerramento da escrita, o servidor aplica o modo escolhido: exclusão lógica preserva artefatos ou exclusão definitiva remove em cascata os nós dependentes exclusivos")
	AbortWorkFinished = cause("work_finished", "Worker finalizado normalmente",
		"O Worker concluiu normalmente e o motor liberou seu contexto em detachWork. Não se trata de falha; se aparecer em uma mensagem de interrupção, houve corrida entre o cancelamento e o encerramento")
	AbortPausedRaceGuard = cause("paused_race_guard", "Execução recusada (tarefa pausada)",
		"Como a tarefa está pausada, o motor recusou emitir novo contexto de execução para evitar corrida entre claim e pausa; a intenção coletada retornou para a fronteira")

	// Main Agent and standalone conversation contexts.
	AbortChatStoppedByUser = cause("chat_stopped_by_user", "Usuário interrompeu o turno de chat",
		"O usuário clicou em parar, interrompendo a execução atual do Agente Principal ou agente de conversa. As atividades já registradas são mantidas e novas mensagens podem ser enviadas normalmente")
	AbortChatPausedWithTask = cause("chat_paused_with_task", "Chat interrompido pela pausa da tarefa",
		"Ao pausar a tarefa, a execução em andamento do Agente Principal também foi cancelada. As atividades anteriores são mantidas; ao retomar a tarefa, este turno não será reexecutado automaticamente")
	AbortChatTurnFinished = cause("chat_turn_finished", "Turno de chat finalizado normalmente",
		"Este turno de conversa terminou normalmente e o servidor está liberando o contexto. Não se trata de falha; caso apareça em erro de cancelamento, houve corrida com o encerramento")

	// Process-level and per-run hard backstop.
	AbortShutdown = cause("shutdown", "Servidor em encerramento",
		"O processo backend recebeu SIGINT ou SIGTERM para reinício, atualização ou encerramento. Todos os agentes ativos foram cancelados; intenções remanescentes em running voltarão para open após o reinício")
	AbortRunHardTimeout = cause("run_hard_timeout", "Limite rígido de tempo atingido",
		"A execução ultrapassou o orçamento de tempo e a margem adicional, indicando que o modelo ou uma ferramenta travou sem responder e impediu o encerramento normal. Verifique a última chamada de ferramenta pendente antes da interrupção")
)

// AbortReason resolves the named cause attached to a cancelled run context.
func AbortReason(ctx context.Context) (code, short, text string, ok bool) {
	c := context.Cause(ctx)
	if c == nil {
		return "", "", "", false
	}
	var ac *AbortCause
	if errors.As(c, &ac) {
		return ac.Code, ac.Short, ac.Text, true
	}
	switch {
	case errors.Is(c, context.DeadlineExceeded):
		return "deadline_exceeded", "Prazo do contexto superior esgotado",
			"O contexto superior atingiu o deadline sem anexar motivo nomeado via WithTimeoutCause: " + c.Error(), true
	case errors.Is(c, context.Canceled):
		return "canceled_no_cause", "Cancelamento sem motivo informado",
			"O contexto superior foi cancelado sem motivo nomeado via context.WithCancelCause; registre a causa em agent/cancelcause.go e associe ao ponto de cancelamento", true
	default:
		return "other", firstLine(c.Error(), 80), c.Error(), true
	}
}
