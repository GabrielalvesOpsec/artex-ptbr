package server

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"strings"

	"github.com/Autumn-27/artex/intercept"
	actool "github.com/Autumn-27/norma/tool"
)

type findingReviewDecision struct {
	FindingID         int64  `json:"finding_id"`
	Verdict           string `json:"verdict"`
	Reason            string `json:"reason"`
	RootCauseEvidence string `json:"root_cause_evidence"`
}
type findingReviewConclusion struct {
	Summary   string                  `json:"summary"`
	Decisions []findingReviewDecision `json:"decisions"`
}

func (s *Server) isHistoricalFindingReview(conv int64) (bool, error) {
	var exists bool
	err := s.m.pg.QueryRow(`SELECT EXISTS(SELECT 1 FROM finding_case_review_runs WHERE conversation_id=$1)`, conv).Scan(&exists)
	return exists, err
}

func (s *Server) toolCompleteFindingCaseReview() actool.CoreTool {
	decision := objSchema(map[string]any{
		"finding_id":          idParam("ID do registro independente de achado selecionado"),
		"verdict":             map[string]any{"type": "string", "enum": []string{"independent", "merged"}},
		"reason":              strParam("Justificativa da decisão, citando pontos em comum ou caminhos de código distintos respaldados por evidências; igualdade apenas de tipo, título ou ativo não comprova mesma causa raiz"),
		"root_cause_evidence": strParam("Material específico do relatório/evidência original que sustenta a mesma causa raiz ou causas raiz distintas; quando não for possível confirmar a mesma causa raiz, classifique como independent e justifique")}, "finding_id", "verdict", "reason", "root_cause_evidence")
	return wrTool("complete_finding_case_review", "Antes de encerrar a revisão histórica/mesclagem automática, envie a conclusão de causa raiz de cada registro pendente para validação: todos os registros devem ter sido lidos; para mesclados, basta estarem em uma pasta ativa e o relatório unificado pode ser completado depois. Se a validação falhar, não declare conclusão.", objSchema(map[string]any{"summary": strParam("Resumo do resultado da revisão"), "decisions": map[string]any{"type": "array", "items": decision}}, "summary", "decisions"), func(ctx context.Context, raw json.RawMessage) (actool.Result, error) {
		var a findingReviewConclusion
		if err := json.Unmarshal(raw, &a); err != nil {
			return actool.Errorf(err.Error()), nil
		}
		conv := intercept.ConvIDFromContext(ctx)
		if err := s.saveFindingReviewConclusion(ctx, conv, a); err != nil {
			return actool.Errorf(err.Error()), nil
		}
		return actool.Text("Validação da revisão histórica aprovada; registros e relatórios originais preservados e decisões individuais de causa raiz salvas."), nil
	})
}

func (s *Server) saveFindingReviewConclusion(ctx context.Context, conv int64, a findingReviewConclusion) error {
	if conv <= 0 {
		return errors.New("disponível apenas em sessões de revisão histórica com contexto")
	}
	return s.m.pg.WithEvidenceTx(ctx, func(tx *sql.Tx) error {
		var idsRaw, readsRaw json.RawMessage
		var state string
		if err := tx.QueryRow(`SELECT finding_ids,reviewed_ids,state FROM finding_case_review_runs WHERE conversation_id=$1 FOR UPDATE`, conv).Scan(&idsRaw, &readsRaw, &state); err != nil {
			return err
		}
		if state != "running" {
			return errors.New("a sessão de revisão não está em execução; não é possível enviar para validação")
		}
		var ids, reads []int64
		if err := json.Unmarshal(idsRaw, &ids); err != nil {
			return err
		}
		if err := json.Unmarshal(readsRaw, &reads); err != nil {
			return err
		}
		read := map[int64]bool{}
		for _, id := range reads {
			read[id] = true
		}
		decisions := map[int64]findingReviewDecision{}
		for _, d := range a.Decisions {
			if _, ok := decisions[d.FindingID]; ok {
				return errors.New("ID de decisão duplicado")
			}
			decisions[d.FindingID] = d
		}
		if strings.TrimSpace(a.Summary) == "" || len(ids) != len(decisions) {
			return errors.New("é necessário fornecer um resumo e decisões individuais cobrindo todos os registros selecionados")
		}
		for _, id := range ids {
			d, ok := decisions[id]
			if !ok || !read[id] {
				return fmt.Errorf("leia primeiro o registro selecionado #%d com get_finding_record antes de avaliá-lo", id)
			}
			if strings.TrimSpace(d.Reason) == "" || strings.TrimSpace(d.RootCauseEvidence) == "" {
				return fmt.Errorf("o registro #%d não possui justificativa ou evidência de causa raiz", id)
			}
			var cid sql.NullInt64
			if err := tx.QueryRow(`SELECT m.case_id FROM findings f LEFT JOIN finding_case_members m ON m.finding_id=f.id WHERE f.id=$1`, id).Scan(&cid); err != nil {
				return err
			}
			switch d.Verdict {
			case "merged":
				if !cid.Valid {
					return fmt.Errorf("o registro #%d ainda não foi consolidado", id)
				}
			case "independent":
				if cid.Valid {
					return fmt.Errorf("o registro #%d já pertence a uma pasta e não pode ser marcado como independente", id)
				}
			default:
				return errors.New("tipo de veredito inválido")
			}
			if cid.Valid {
				var active bool
				if err := tx.QueryRow(`SELECT active FROM finding_cases WHERE id=$1 FOR SHARE`, cid.Int64).Scan(&active); err != nil {
					return err
				}
				if !active {
					return fmt.Errorf("a pasta #%d está fechada", cid.Int64)
				}
			}
		}
		raw, err := json.Marshal(a)
		if err != nil {
			return err
		}
		_, err = tx.Exec(`UPDATE finding_case_review_runs SET conclusion=$2 WHERE conversation_id=$1`, conv, string(raw))
		return err
	})
}

func (s *Server) validateFindingReviewCompletion(conv int64) error {
	var raw json.RawMessage
	if err := s.m.pg.QueryRow(`SELECT conclusion FROM finding_case_review_runs WHERE conversation_id=$1`, conv).Scan(&raw); err != nil {
		return err
	}
	var a findingReviewConclusion
	if err := json.Unmarshal(raw, &a); err != nil {
		return err
	}
	if len(a.Decisions) == 0 {
		return errors.New("revisão não aprovada na validação: decisões individuais de causa raiz não foram enviadas via complete_finding_case_review; verifique o histórico de execução")
	}
	// Recheck after the last model turn; concurrent evidence changes invalidate completion.
	return s.saveFindingReviewConclusion(context.Background(), conv, a)
}

// Require substantive sections and balanced fenced blocks. This validates report
// completeness, not the truth of a model's root-cause claim or a live exploit.
func validateUnifiedFindingReport(report string) error {
	aliases := [][]string{
		{"resumo", "visão geral", "visao geral", "概述", "overview", "summary"},
		{"impacto", "影响", "impact"},
		{"pré-requisito", "pre-requisito", "pré-requisitos", "pre-requisitos", "precondição", "precondicao", "condições prévias", "condicoes previas", "前置", "prerequisite", "precondition"},
		{"reprodução", "reproducao", "reproduzir", "复现", "reproduction", "reproduce"},
		{"evidência", "evidencia", "evidências", "evidencias", "证据", "evidence"},
		{"poc", "prova de conceito", "script completo", "script de verificação", "script de verificacao", "完整脚本", "验证脚本", "proof of concept"},
		{"causa raiz", "causa-raiz", "根因", "root cause"},
		{"correção", "correcao", "remediação", "remediacao", "mitigação", "mitigacao", "recomendação", "recomendacao", "recomendações", "recomendacoes", "修复", "remediation", "recommendation", "fix"},
	}
	names := []string{"Resumo", "Impacto", "Pré-requisitos", "Passos de reprodução", "Evidências", "PoC", "Análise de causa raiz", "Recomendações de correção"}
	found := make([]bool, len(aliases))
	current := -1
	hasContent := false
	fence := ""
	finish := func() {
		if current >= 0 && hasContent {
			found[current] = true
		}
	}
	for _, line := range strings.Split(report, "\n") {
		t := strings.TrimSpace(line)
		if strings.HasPrefix(t, "```") || strings.HasPrefix(t, "~~~") {
			marker := t[:3]
			if fence == "" {
				fence = marker
			} else if fence == marker {
				fence = ""
			}
			continue
		}
		if fence != "" {
			if t != "" {
				hasContent = true
			}
			continue
		}
		if strings.HasPrefix(t, "#") {
			heading := strings.TrimLeft(t, "#")
			if len(heading) == len(t) || !strings.HasPrefix(heading, " ") {
				continue
			}
			// Subheadings belong to the current section unless they start another required section.
			next := -1
			lower := strings.ToLower(heading)
			for i, words := range aliases {
				for _, word := range words {
					if strings.Contains(lower, word) {
						next = i
						break
					}
				}
				if next >= 0 {
					break
				}
			}
			if next >= 0 {
				finish()
				current = next
				hasContent = false
			}
			continue
		}
		if t != "" && t != "---" && t != "***" && t != ">" {
			hasContent = true
		}
	}
	finish()
	if fence != "" {
		return errors.New("bloco de código não fechado no relatório unificado (possível truncamento); complete-o antes de salvar")
	}
	missing := []string{}
	for i, ok := range found {
		if !ok {
			missing = append(missing, names[i])
		}
	}
	if len(missing) > 0 {
		return fmt.Errorf("o relatório unificado não contém conteúdo nas seguintes seções: %s; complete-as antes de salvar", strings.Join(missing, ", "))
	}
	return nil
}

func (s *Server) historicalFindingReviewSelection(ctx context.Context) ([]int64, error) {
	conv := intercept.ConvIDFromContext(ctx)
	if conv == 0 {
		return nil, nil
	}
	var raw json.RawMessage
	err := s.m.pg.QueryRow(`SELECT finding_ids FROM finding_case_review_runs WHERE conversation_id=$1`, conv).Scan(&raw)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	ids := []int64{}
	err = json.Unmarshal(raw, &ids)
	return ids, err
}
