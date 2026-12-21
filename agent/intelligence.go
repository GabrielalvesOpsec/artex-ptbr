package agent

import (
	"context"
	"encoding/json"
	"fmt"

	"github.com/Autumn-27/artex/db"
	actool "github.com/Autumn-27/norma/tool"
)

// Missing host/setting means off. Rechecked on every write for running sessions.
var IntelligenceEnabled func() bool
var IntelligenceRecord func(context.Context, int64, int64, string, db.IntelligenceInput) (int64, error)
var CredentialRecorded func()

func intelligenceEnabled() bool { return IntelligenceEnabled != nil && IntelligenceEnabled() }
func intelligenceSchema() map[string]any {
	return obj(map[string]any{
		"kind":       map[string]any{"type": "string", "enum": []string{"credential", "lead", "sensitive_data"}},
		"title":      str("Título curto; proibido incluir senhas, tokens ou dados sensíveis em claro"),
		"content":    str("Informação efetivamente obtida. Para credenciais, use string JSON com usuário/senha/token etc.; para dados sensíveis, informe apenas poucas amostras, quantidade e localização do arquivo, nunca copie o banco inteiro"),
		"evidence":   str("Fonte real: comando/requisição/resposta/localização de arquivo e observação-chave; proibido inventar"),
		"confidence": map[string]any{"type": "string", "enum": []string{"observed", "inferred"}},
		"status":     str("Credencial: unverified/verified/invalid; pista (lead): pending/in_progress/dismissed/converted; dado sensível: suspected/confirmed/dismissed. Se omitido, usa padrão conservador; verified exige evidência real de autenticação bem-sucedida"),
		"asset_ids":  map[string]any{"type": "array", "items": map[string]any{"type": "integer"}},
	}, "kind", "title", "content", "evidence", "confidence")
}
func (t *ToolSet) saveIntelligence(ctx context.Context, nodeID int64, in db.IntelligenceInput) (int64, error) {
	if !intelligenceEnabled() || IntelligenceRecord == nil {
		return 0, fmt.Errorf("registro automático de inteligência da tarefa está desativado")
	}
	taskID := t.taskID
	if taskID <= 0 {
		taskID = RunInfoFrom(ctx).TaskID
	}
	if taskID <= 0 {
		return 0, fmt.Errorf("inteligência da tarefa exige contexto de tarefa ativo")
	}
	if nodeID <= 0 {
		nodeID = t.ownerNode
	}
	if nodeID <= 0 {
		nodeID = RunInfoFrom(ctx).IntentID
	}
	id, err := IntelligenceRecord(ctx, taskID, nodeID, t.worker, in)
	if err == nil {
		t.writes.Intelligence++
	}
	return id, err
}
func (t *ToolSet) recordIntelligence() actool.CoreTool {
	return writeTool("record_intelligence", "Registra credenciais, pistas relevantes ou dados sensíveis realmente obtidos na tarefa atual. A tarefa e a origem de execução são vinculadas pelo sistema; descobrir uma credencial não equivale a validação bem-sucedida. Registros duplicados são deduplicados. Credenciais enviadas via insert_assets.auth já são cadastradas automaticamente; não duplique a chamada.", intelligenceSchema(), func(ctx context.Context, raw json.RawMessage) (actool.Result, error) {
		var in db.IntelligenceInput
		if err := json.Unmarshal(raw, &in); err != nil {
			return actool.Errorf("parâmetros de inteligência inválidos"), nil
		}
		id, err := t.saveIntelligence(ctx, 0, in)
		if err != nil {
			return actool.Errorf(err.Error()), nil
		}
		return actool.Text(fmt.Sprintf("intelligence recorded: %d", id)), nil
	})
}
func intelligenceWorkflow(ctx context.Context, tools []actool.CoreTool) ([]actool.CoreTool, string) {
	enabled := intelligenceEnabled() && RunInfoFrom(ctx).TaskID > 0
	out := make([]actool.CoreTool, 0, len(tools))
	hasRecord := false
	hasFact := false
	for _, tool := range tools {
		if tool.Name() == "record_intelligence" {
			if !enabled {
				continue
			}
			hasRecord = true
		}
		if tool.Name() == "record_fact" {
			raw, _ := json.Marshal(tool.InputSchema())
			var schema map[string]any
			if json.Unmarshal(raw, &schema) == nil {
				props, _ := schema["properties"].(map[string]any)
				if props != nil {
					delete(props, "intelligence")
					if enabled {
						props["intelligence"] = map[string]any{"type": "array", "maxItems": 20, "description": "Grava itens de inteligência junto com o fato usando os mesmos campos de record_intelligence, dispensando chamada separada", "items": intelligenceSchema()}
						hasFact = true
					}
				}
				tool = DecorateTool(tool, tool.Description(), schema)
			}
		}
		out = append(out, tool)
	}
	guide := ""
	if enabled && (hasRecord || hasFact) {
		guide = "\n\n**Registro de inteligência da tarefa ativado**: ao descobrir credenciais, pistas relevantes para continuidade ou dados sensíveis reais, grave imediatamente em formato estruturado sem aguardar pedido do usuário; revise eventuais pendências antes de encerrar. record_fact aceita o array intelligence junto com cada fato ou em lotes de facts; para gravação isolada, use record_intelligence (quando disponível). Credenciais em insert_assets.auth já são registradas automaticamente pelo backend — não duplique. Registre apenas informações novas e valiosas; banners comuns e estados de porta continuam apenas como fact. Nunca coloque segredos em claro em title; informe o conteúdo real e a origem em content/evidence. Credenciais iniciam como não verificadas e só devem receber verified após autenticação real bem-sucedida; inferências devem usar inferred; para dados sensíveis, informe tipo, quantidade, poucas amostras e localização do arquivo, nunca copie o banco inteiro."
	}
	return out, guide
}
