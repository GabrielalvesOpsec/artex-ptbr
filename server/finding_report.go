package server

import (
	"fmt"
	"net/http"
	"strconv"
	"strings"

	"github.com/Autumn-27/artex/db"
)

// generateFindingReport requeues the existing reporter workflow for a finding.
// This is intentionally separate from report_finding: a restart can leave a
// finding persisted while the one-shot trigger conversation is gone.
func (s *Server) generateFindingReport(w http.ResponseWriter, r *http.Request) {
	id, ok := pathInt(r, "id")
	if !ok || id <= 0 {
		writeErr(w, http.StatusBadRequest, "bad finding id")
		return
	}
	f, err := s.m.pg.GetFinding(id)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, err.Error())
		return
	}
	if f == nil {
		writeErr(w, http.StatusNotFound, "finding not found")
		return
	}
	if f.NodeID == nil || *f.NodeID <= 0 {
		writeErr(w, http.StatusConflict, "O achado não possui nó de exploração disponível; não é possível gerar passos de reprodução")
		return
	}
	reporter, err := s.m.pg.GetAgentByKey("reporter")
	if err != nil {
		writeErr(w, http.StatusInternalServerError, err.Error())
		return
	}
	if reporter == nil || !reporter.Enabled {
		writeErr(w, http.StatusConflict, "O agente de relatórios não está habilitado; ative reporter em Gerenciamento de Agentes")
		return
	}
	if s.resolveChatAgent(&db.Conversation{AgentKey: reporter.Key}) == nil {
		writeErr(w, http.StatusServiceUnavailable, s.chatUnavailableReason())
		return
	}
	if s.ctx.Err() != nil {
		writeErr(w, http.StatusServiceUnavailable, "O serviço está sendo encerrado")
		return
	}

	var taskID int64
	var taskDesc, taskGoal string
	if f.TaskID != nil {
		taskID = *f.TaskID
		if task := s.m.ResolveTask(strconv.FormatInt(taskID, 10)); task != nil {
			taskDesc, taskGoal = task.Description, task.Goal
		}
	}
	message := manualFindingReportMessage(f, taskID)
	conversation, err := s.m.pg.CreateConversation("reporter", fmt.Sprintf("Relatório de achado · finding#%d", f.ID), nil)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, "Falha ao criar conversa de relatório: "+err.Error())
		return
	}
	if err := s.m.pg.SetFindingReportConversationID(f.ID, conversation.ID); err != nil {
		writeErr(w, http.StatusInternalServerError, "Falha ao vincular conversa de relatório: "+err.Error())
		return
	}
	s.StartTriggeredRunWithConversation(
		"reporter",
		fmt.Sprintf("Geração manual de passos e relatório · finding#%d", f.ID),
		message,
		taskID,
		false,
		taskDesc,
		taskGoal, conversation.ID,
	)
	writeJSON(w, http.StatusAccepted, map[string]any{
		"queued":          true,
		"agent_key":       "reporter",
		"finding_id":      f.ID,
		"finding_node_id": *f.NodeID,
		"conversation_id": conversation.ID,
	})
}

func manualFindingReportMessage(f *db.DBFinding, taskID int64) string {
	var b strings.Builder
	b.WriteString("[Regeneração manual de passos e relatório] Este é um achado já registrado. Gere os passos estruturados de reprodução e o relatório detalhado completo para este achado; não crie um novo registro de achado e não modifique nem exclua as evidências originais.\n")
	fmt.Fprintf(&b, "ID do registro independente de achado (finding_id)=%d; ID do nó de exploração (finding_node_id)=%d.\n", f.ID, *f.NodeID)
	if taskID > 0 {
		fmt.Fprintf(&b, "ID da tarefa de origem=%d.\n", taskID)
	}
	b.WriteString("Leia primeiro a lista atual de evidências e version via get_finding_traffic(finding_id), depois consulte os detalhes do nó e o histórico de execução da tarefa; utilize apenas requisições, respostas e evidências de execução realmente salvas, sem inventar passos ou pacotes.\n")
	b.WriteString("O relatório deve conter \"Resumo\", \"Impacto e riscos\", \"Escopo afetado\", \"Passos de reprodução\", \"Análise de causa raiz\" e \"Recomendações de correção\", detalhando os passos de reprodução como \"Passo 1, Passo 2 ...\". Os pacotes devem referenciar apenas tráfego real vinculado a este achado.\n")
	b.WriteString("Por fim, chame update_finding_report: use o ID do nó de exploração em finding_id e a versão de evidências recém-lida em evidence_version; salve o corpo do relatório em Markdown.")
	return b.String()
}
