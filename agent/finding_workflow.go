package agent

import (
	"encoding/json"
	"fmt"

	"github.com/Autumn-27/artex/db"
	actool "github.com/Autumn-27/norma/tool"
)

const findingIDGuidance = "\n\n**Convenção de IDs de vulnerabilidade**: finding_id é o ID do registro independente do achado; finding_node_id é o ID do nó no grafo de exploração. O campo id retornado por list_findings / list_task_findings / node_detail / get_task_node_detail corresponde ao ID do nó de exploração — leia o ID independente no campo finding_id da mesma resposta. Use o finding_id independente em get_finding_traffic / bind_finding_traffic. O parâmetro finding_id do método legado update_finding_report ainda recebe finding_node_id. Nunca use o número da primeira linha de report_finding em ferramentas de evidência nem tente adivinhar outros números após erro de ID."

// The server supplies the persisted setting. A missing setting/host is off.
// Consulted at assembly and again on writes so an already-running session
// cannot keep binding after the user switches the feature off.
var FindingTrafficBindingEnabled func() bool

func findingTrafficBindingEnabled() bool {
	return FindingTrafficBindingEnabled != nil && FindingTrafficBindingEnabled()
}

// Applied after ToolResolve: user descriptions and prompts remain intact, while
// all actual reporters (including Planner and custom chat agents) see the same
// API contract. Disabled/unbound tools are never reintroduced here.
func findingWorkflowTools(agentKey string, tools []actool.CoreTool) ([]actool.CoreTool, string) {
	if !findingTrafficBindingEnabled() {
		out := make([]actool.CoreTool, 0, len(tools))
		for _, tool := range tools {
			if tool.Name() == "bind_finding_traffic" {
				continue
			}
			if agentKey == "reporter" && (tool.Name() == "traffic_search" || tool.Name() == "traffic_get" || tool.Name() == "traffic_blob") {
				continue
			}
			switch tool.Name() {
			case "report_finding", "add_hint", "add_task_hint":
				// Work on a copy: toggling back on must restore the original schema.
				raw, _ := json.Marshal(tool.InputSchema())
				var schema map[string]any
				if json.Unmarshal(raw, &schema) == nil {
					stripTrafficParameters(schema)
					tool = DecorateTool(tool, tool.Description(), schema)
				}
			}
			out = append(out, tool)
		}
		return out, ""
	}
	out := append([]actool.CoreTool(nil), tools...)
	has := map[string]bool{}
	for i, tool := range out {
		has[tool.Name()] = true
		note := ""
		switch tool.Name() {
		case "report_finding":
			note = "\nPor padrão, o agente de relatório revisa e vincula o tráfego antes de redigir o relatório. O relator deve preservar em evidence os comandos de validação, saídas-chave, IDs reais de tráfego já conhecidos e sua finalidade para conferência pelo agente de relatório, sem precisar pesquisar tráfego extra apenas para vincular. Vinculação imediata explícita continua compatível via traffic_refs ou evidence_hint_id (este último lê as referências estruturadas de um hint da tarefa atual); qualquer item inválido faz a chamada falhar por completo. Para TCP/sem tráfego, omita esses parâmetros opcionais. Retorna finding_id (registro independente) e finding_node_id (nó de exploração)."
		case "add_hint", "add_task_hint":
			note = "\nAo repassar uma vulnerabilidade confirmada, inclua em traffic_refs do hint correspondente os IDs de tráfego verificados, finalidade, observação e ordem (no topo para item único ou dentro do elemento correspondente em hints) e explique em text qual vulnerabilidade específica ele comprova. Não repasse apenas texto descartando referências de tráfego já existentes. Candidatos não verificados não devem ser enviados como evidência."
		case "get_finding_traffic", "bind_finding_traffic", "list_findings", "list_task_findings", "node_detail", "get_task_node_detail", "update_finding_report":
			note = findingIDGuidance
		}
		if note != "" {
			out[i] = DecorateTool(tool, tool.Description()+note, tool.InputSchema())
		}
	}
	guidance := ""
	if has["report_finding"] || has["add_task_hint"] || has["add_hint"] {
		guidance = "\n\n**Repasse de evidências de tráfego (opcional)**: a vinculação automática é feita por padrão pelo agente de relatório após o registro da vulnerabilidade e antes da redação do relatório. O relator deve manter em evidence os comandos de validação, saídas principais, IDs reais de tráfego já disponíveis e sua função (com intent_id na tarefa) para rastreabilidade, sem precisar buscar tráfego extra só para vincular. Quando Auto / Planejador registrarem em nome de um worker, nunca descartem referências já obtidas. add_hint / add_task_hint aceitam traffic_refs para repasse; a vinculação explícita imediata continua compatível via traffic_refs / evidence_hint_id em report_finding. Em falhas TCP ou sem captura, registre normalmente sem adivinhar IDs nem repetir sondagens só para capturar tráfego."
		if has["add_task_hint"] && !has["add_hint"] {
			guidance += "\nQuando o chat da plataforma não tiver contexto de tarefa, não chame report_finding diretamente; repasse para a tarefa correspondente via add_task_hint para que o agente da tarefa registre e confirme o resultado com list_task_findings."
		}
		if has["prove_goal"] || has["goal_met"] {
			guidance += "\nAntes de marcar um objetivo como concluído, finalize o registro/repasse das evidências já obtidas. Não encerre a tarefa nem cancele Workers apenas porque o texto do achado foi gravado se o repasse de evidências ainda estiver pendente; quando não houver tráfego HTTP, não aguarde nem force captura."
		}
	}
	if has["update_finding_report"] && has["bind_finding_traffic"] && has["get_finding_traffic"] {
		guidance += "\n\n**Associação automática de tráfego antes do relatório (ativada)**: você é responsável por conferir e vincular o tráfego da vulnerabilidade acionada antes de redigir o relatório. Obtenha primeiro os valores exatos de finding_id e finding_node_id no JSON retornado por report_finding ou via get_task_node_detail / list_task_findings. Leia os detalhes do achado, o histórico de execução da intenção correspondente e a lista de evidências já existente, priorizando IDs reais repassados pelo relator. Se a verificação for HTTP e as ferramentas de tráfego estiverem disponíveis, filtre candidatos com traffic_search e confira um a um com traffic_get se a requisição/resposta realmente comprova a vulnerabilidade; domínio e horário servem apenas para filtro, não provam vínculo. Associe as evidências confirmadas na ordem de reprodução via bind_finding_traffic(finding_id, traffic_refs), escolhendo baseline / proof / verification / supporting e explicando o papel. Atue somente na vulnerabilidade atual, sem duplicar registros nem ressonar o alvo. Após vincular com sucesso, chame novamente get_finding_traffic para obter a version mais recente, leia o conteúdo necessário e passe essa version real em evidence_version ao chamar update_finding_report (cujo parâmetro finding_id continua usando finding_node_id). Não duplique vínculos já existentes. Para TCP, tráfego não capturado, ferramenta indisponível ou ausência de correspondência exata, pule a vinculação automática, escreva o relatório com base nas evidências textuais/de comando e informe o motivo, nunca adivinhando IDs. Em caso de falha na vinculação, não declare sucesso; preserve as evidências existentes e registre o motivo no relatório."
	}
	if guidance != "" || has["get_finding_traffic"] || has["update_finding_report"] {
		guidance += "\n\n**Convenção de ID de tráfego**: o ID exibido/copiado na página de tráfego é exatamente o campo id retornado por traffic_search e a string usada em traffic_get(id) e traffic_refs[].traffic_id. Ele não é o número da linha na listagem e não muda com paginação, ordenação ou filtros. Quando o usuário informar o ID completo, priorize lê-lo e verificá-lo diretamente com traffic_get sem alterar, truncar ou adivinhar; preserve o ID completo ao citar evidências no relatório para facilitar a busca na tela de tráfego." + findingIDGuidance
	}
	return out, guidance
}

func stripTrafficParameters(schema map[string]any) {
	props, _ := schema["properties"].(map[string]any)
	delete(props, "traffic_refs")
	delete(props, "evidence_hint_id")
	if required, ok := schema["required"].([]any); ok {
		kept := required[:0]
		for _, key := range required {
			if key != "traffic_refs" && key != "evidence_hint_id" {
				kept = append(kept, key)
			}
		}
		schema["required"] = kept
	}
	if hints, ok := props["hints"].(map[string]any); ok {
		if items, ok := hints["items"].(map[string]any); ok {
			stripTrafficParameters(items)
		}
	}
}

// HintTrafficSchema is shared by the task-local and cross-task hint tools.
func HintTrafficSchema() map[string]any {
	return map[string]any{"type": "array", "description": "Opcional: referências de tráfego verificadas e correspondentes à vulnerabilidade específica deste hint, mantendo a ordem; após o repasse, report_finding pode receber evidence_hint_id para carregar essas referências.", "items": obj(map[string]any{"traffic_id": str("ID real do tráfego"), "role": str("baseline / proof / verification / supporting"), "note": str("Qual conclusão este tráfego comprova")}, "traffic_id")}
}

func (t *ToolSet) findingRefsFromHint(hintID int64, explicit []db.TrafficRef) ([]db.TrafficRef, error) {
	if hintID <= 0 {
		return db.NormalizeTrafficRefs(explicit)
	}
	n, err := t.ts.GetNode(hintID) // local store only: inherited hints cannot supply evidence
	if err != nil {
		return nil, err
	}
	if n == nil || n.Kind != db.KindHint {
		return nil, fmt.Errorf("evidence_hint_id=%d deve ser um nó de hint da tarefa atual (hints herdados não podem ser vinculados diretamente)", hintID)
	}
	var payload struct {
		Refs []db.TrafficRef `json:"traffic_refs"`
	}
	if err := json.Unmarshal(n.Payload, &payload); err != nil {
		return nil, err
	}
	return db.NormalizeTrafficRefs(append(append([]db.TrafficRef{}, explicit...), payload.Refs...))
}
