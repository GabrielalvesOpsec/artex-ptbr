package agent

import (
	"context"
	"fmt"
	"strings"
	"time"

	"github.com/Autumn-27/norma/harness"
)

// runTrace retains the latest tool call so an interrupted run can identify the
// operation that was still in flight.
type runTrace struct {
	startedAt time.Time
	id        string
	name      string
	input     string
	at        time.Time
	pending   bool
}

func (t *runTrace) start(id, name, input string) {
	t.id, t.name, t.input, t.at, t.pending = id, name, input, time.Now(), true
}

func (t *runTrace) done(id string) {
	if id == t.id {
		t.pending = false
	}
}

var reasonHint = map[harness.TerminalReason]string{
	harness.ReasonCompleted:         "O modelo concluiu o turno normalmente sem deixar resumo textual; consulte os registros de chamadas de ferramentas desta rodada para fatos e ativos",
	harness.ReasonMaxTurns:          "Limite de passos atingido (MaxTurns): o SDK executou o encerramento e gravou fatos/ativos; a intenção foi marcada como exhausted para o Planejador ajustar a estratégia, sem tratar como erro",
	harness.ReasonTimeout:           "Orçamento de tempo da execução atingido (MaxDuration): ferramentas em andamento foram interrompidas para encerramento e gravação de fatos/ativos; a intenção foi marcada como exhausted",
	harness.ReasonModelError:        "Falha na chamada ao modelo/API (rede, autenticação, rate limit, 5xx do provedor etc.); após esgotar retentativas, a intenção foi marcada como blocked — inspecione o trace (get_worker_trace) antes de reenviar ou mudar de estratégia",
	harness.ReasonBlockingLimit:     "Limite rígido da janela de contexto atingido antes do envio da requisição; reduza a granularidade da intenção ou compacte saídas de ferramentas",
	harness.ReasonPromptTooLong:     "Prompt excessivamente longo mesmo após esgotar as tentativas de compactação de contexto; não foi possível prosseguir",
	harness.ReasonImageError:        "O modelo atual não suporta o conteúdo multimodal desta rodada; troque para um modelo com suporte a visão ou evite retorno de imagens pelas ferramentas",
	harness.ReasonStopHookPrevented: "O hook Stop impediu o encerramento do turno e a execução não conseguiu continuar; verifique se as regras de Guard da tarefa estão excessivamente restritivas",
	harness.ReasonHookStopped:       "Uma ferramenta ou hook interrompeu ativamente a execução (por exemplo, alvo fora do escopo ou comando proibido); verifique a mensagem de bloqueio no último tool_result",
	harness.ReasonAbortedStreaming:  "Execução cancelada durante o streaming de saída do modelo",
	harness.ReasonAbortedTools:      "Execução cancelada durante a execução de ferramentas",
}

// terminalText renders a terminal event with no final text into a compact summary
// and a Markdown detail block.
func terminalText(ctx context.Context, term *harness.Terminal, tr *runTrace) (string, string) {
	reason := term.Reason
	aborted := reason == harness.ReasonAbortedStreaming || reason == harness.ReasonAbortedTools
	// Prompt may return ctx.Err directly without a terminal event. Preserve the
	// cancellation cause instead of falling back to an empty/unknown terminal reason.
	if reason == "" && ctx.Err() != nil {
		aborted = true
	}

	var sum string
	if aborted {
		_, short, _, ok := AbortReason(ctx)
		if !ok {
			short = "motivo de cancelamento indisponível"
		}
		stage := "durante a execução"
		switch reason {
		case harness.ReasonAbortedStreaming:
			stage = "na saída do modelo"
		case harness.ReasonAbortedTools:
			stage = "na execução de ferramenta"
		}
		sum = "(Execução interrompida: " + short + "; parou " + stage + progressSuffix(term, tr) + ", não concluída)"
	} else if reason == harness.ReasonMaxTurns || reason == harness.ReasonTimeout {
		sum = "(Limite de orçamento de execução atingido (" + string(reason) + "), encerramento concluído com fatos gravados" + progressSuffix(term, tr) + "; sem resumo textual)"
	} else {
		hint := terminalReasonHint(reason)
		sum = "(Sem resumo textual; estado final " + terminalReasonLabel(reason) + ": " + firstLine(hint, 80) + ")"
	}

	var b strings.Builder
	b.WriteString(sum)
	b.WriteString("\n\n")
	displayReason := terminalReasonLabel(reason)
	fmt.Fprintf(&b, "- **Estado final**: `%s` - %s\n", displayReason, terminalReasonHint(reason))
	if aborted {
		code, _, why, ok := AbortReason(ctx)
		if ok {
			fmt.Fprintf(&b, "- **Motivo da interrupção** (`%s`): %s\n", code, why)
		} else {
			b.WriteString("- **Motivo da interrupção**: indisponível; o cancelamento pode não ter anexado motivo via context.WithCancelCause\n")
		}
	}
	if term.Err != nil {
		fmt.Fprintf(&b, "- **Erro subjacente**: `%v`\n", term.Err)
	}
	if aborted && strings.TrimSpace(term.Text) != "" {
		b.WriteString("- **Saída parcial gerada antes do cancelamento**:\n\n")
		b.WriteString(term.Text)
		b.WriteString("\n\n")
	}
	if term.Turns > 0 {
		fmt.Fprintf(&b, "- **Executado**: %d turnos do modelo\n", term.Turns)
	}
	if !tr.startedAt.IsZero() {
		fmt.Fprintf(&b, "- **Duração desta execução**: %s\n", roundDur(time.Since(tr.startedAt)))
	}
	if u := term.Usage; u.InputTokens+u.OutputTokens+u.CacheReadTokens+u.CacheWriteTokens > 0 {
		fmt.Fprintf(&b, "- **Tokens acumulados**: entrada %d / saída %d / leitura de cache %d / escrita de cache %d\n",
			u.InputTokens, u.OutputTokens, u.CacheReadTokens, u.CacheWriteTokens)
	}
	if tr.name == "" {
		b.WriteString("- **Chamadas de ferramenta**: a execução terminou antes de invocar qualquer ferramenta\n")
	} else if tr.pending {
		fmt.Fprintf(&b, "- **Ferramenta em execução na interrupção**: `%s` (em execução há %s, **sem retorno**)\n\n  ```json\n  %s\n  ```\n",
			tr.name, roundDur(time.Since(tr.at)), firstLine(tr.input, 300))
	} else {
		fmt.Fprintf(&b, "- **Última ferramenta antes da interrupção**: `%s` (retornou normalmente)\n", tr.name)
	}
	return sum, b.String()
}

func terminalReasonLabel(reason harness.TerminalReason) string {
	if reason == "" {
		return "context_canceled"
	}
	return string(reason)
}

func terminalReasonHint(reason harness.TerminalReason) string {
	if hint := reasonHint[reason]; hint != "" {
		return hint
	}
	if reason == "" {
		return "O contexto de execução foi cancelado sem gerar evento Terminal subjacente"
	}
	return "Estado final desconhecido; verifique se o harness adicionou um novo TerminalReason"
}

func progressSuffix(term *harness.Terminal, tr *runTrace) string {
	var parts []string
	if term.Turns > 0 {
		parts = append(parts, fmt.Sprintf("%d turnos", term.Turns))
	}
	if !tr.startedAt.IsZero() {
		parts = append(parts, roundDur(time.Since(tr.startedAt)))
	}
	if len(parts) == 0 {
		return ""
	}
	return ", executado por " + strings.Join(parts, " / ")
}

func roundDur(d time.Duration) string {
	switch {
	case d < time.Minute:
		return d.Round(100 * time.Millisecond).String()
	case d < time.Hour:
		return d.Round(time.Second).String()
	default:
		return d.Round(time.Minute).String()
	}
}
