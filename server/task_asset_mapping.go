package server

import (
	"encoding/json"
	"fmt"
	"net/http"
	"strconv"

	"github.com/Autumn-27/artex/db"
)

// taskAssetMapping starts a visible topology-mapping conversation for the task.
// The asset relationship graph remains sourced directly from the database and
// does not depend on this conversation. The conversation is the audit trail for
// the two human-readable reports (asset relationships + network topology).
func (s *Server) taskAssetMapping(w http.ResponseWriter, r *http.Request) {
	t, ok := s.m.Task(r.PathValue("id"))
	if !ok {
		writeErr(w, http.StatusNotFound, "task not found")
		return
	}
	if s.m.pg == nil || s.chatAgentRef() == nil {
		writeErr(w, http.StatusServiceUnavailable, s.chatUnavailableReason())
		return
	}
	if agentInfo, err := s.m.pg.GetAgentByKey("asset_mapper"); err != nil || agentInfo == nil || !agentInfo.Enabled {
		writeErr(w, http.StatusServiceUnavailable, "o agente de mapeamento de topologia de rede não está habilitado")
		return
	}
	taskID, _ := strconv.ParseInt(t.ID, 10, 64)
	message := fmt.Sprintf(`Reorganize a topologia de rede da tarefa #%d e entregue, nesta mesma sessão, dois resultados independentes entre si.

As três zonas são uma restrição rígida da topologia desta tarefa, e não uma formatação opcional:
- internet (zona Internet): domínios raiz públicos, subdomínios, IPs públicos e pontos de entrada externos.
- boundary (zona de Borda): serviços expostos externamente, gateways, aplicações Web ou endpoints; classifique nesta camada apenas quando houver evidência de host/URL público.
- internal (zona Interna): IPs privados, endereços loopback/link-local e as aplicações de negócio, endpoints e bancos de dados hospedados neles.
Os campos zone/zone_reason no resumo de nós representam a classificação oficial calculada pelo backend a partir dos endereços reais e das evidências dos ativos; não reclassifique a zona apenas pelo campo kind. Quando não houver zone ou as evidências forem insuficientes, marque obrigatoriamente como "pendente de verificação" e não invente conexões entre zonas.

A saída deve usar rigorosamente os dois títulos de nível 2 abaixo, sem fundir as seções:
## Resultado de Relacionamento de Ativos
- Use apenas dados reais de ativos da tarefa atual e de suas tarefas diretamente associadas, preservando a hierarquia e a atribuição do inventário de ativos.
- Esta seção descreve o grafo de relacionamento de ativos; não afirme que este agente alterou relacionamentos no inventário nem adicione ativos ausentes do resumo.

## Resultado de Topologia de Rede
- Organize apenas as relações de rede em três camadas (entrada na Internet, serviços de borda e serviços internos de negócio), informando a zona de cada nó.
- Apresente apenas conexões sustentadas por evidências reais de ativos; nos nós de banco de dados, informe o tipo de banco identificável.

Ambos os resultados devem usar exclusivamente dados reais de ativos da tarefa atual e de suas tarefas diretamente associadas; não realize sondagens no alvo, não modifique o inventário de ativos e não descreva conexões sem evidência como rotas verificadas.`, taskID)
	if as := s.m.Assets(); as != nil {
		if graph, err := as.BuildCoverageGraph(taskID, t.ExpID); err == nil {
			type nodeSample struct {
				Key, Kind, Label, Domain, IP, Zone, ZoneReason string
				Port                                           int
				Tested, InScope                                bool
			}
			counts := map[string]int{}
			sample := make([]nodeSample, 0, 60)
			for _, node := range graph.Nodes {
				counts[node.Kind]++
				if len(sample) < 60 {
					sample = append(sample, nodeSample{
						Key: node.Key, Kind: node.Kind, Label: node.Label, Domain: node.Domain,
						IP: node.IP, Port: node.Port, Tested: node.Tested, InScope: node.InScope,
						Zone: node.Zone, ZoneReason: node.ZoneReason,
					})
				}
			}
			edges := graph.Edges
			truncatedEdges := len(edges) > 80
			if truncatedEdges {
				edges = edges[:80]
			}
			snapshot, _ := json.Marshal(map[string]any{
				"nodes_total": len(graph.Nodes), "edges_total": len(graph.Edges),
				"counts_by_kind": counts, "node_sample": sample, "edge_sample": edges,
				"truncated": len(graph.Nodes) > len(sample) || truncatedEdges,
			})
			message += "\n\nResumo real do grafo de ativos da tarefa recém-carregado pela página (baseie a explicação apenas neste resumo e no escopo da tarefa para evitar confundir ativos globais com ativos desta tarefa; não liste individualmente nós omitidos):\n" + string(snapshot)
		}
	}
	title := fmt.Sprintf("Mapeamento de ativos e rede · Tarefa #%d", taskID)
	conversation, err := s.m.pg.CreateConversation("asset_mapper", title, nil)
	if err != nil || conversation == nil {
		writeErr(w, http.StatusInternalServerError, "falha ao criar sessão de mapeamento de topologia")
		return
	}
	if _, err := s.m.pg.AppendConvActivity(conversation.ID, db.Activity{
		Worker: "asset_mapper", Kind: "user", Summary: title, Detail: message,
	}); err != nil {
		writeErr(w, http.StatusInternalServerError, "falha ao gravar na sessão de mapeamento de topologia")
		return
	}
	busyKey := s.convBusyKey(conversation.ID)
	s.chatMu.Lock()
	s.chatBusy[busyKey] = true
	s.chatMu.Unlock()
	s.runConversation(conversation, message, busyKey, message)
	writeJSON(w, http.StatusAccepted, map[string]any{
		"status": "accepted", "agent_key": "asset_mapper", "conversation_id": conversation.ID,
	})
}

func (s *Server) taskAssetMappingStatus(w http.ResponseWriter, r *http.Request) {
	t, ok := s.m.Task(r.PathValue("id"))
	if !ok {
		writeErr(w, http.StatusNotFound, "task not found")
		return
	}
	conversations, err := s.m.pg.ListConversations()
	if err != nil {
		writeErr(w, http.StatusInternalServerError, err.Error())
		return
	}
	title := fmt.Sprintf("Mapeamento de ativos e rede · Tarefa #%s", t.ID)
	legacyTitle1 := fmt.Sprintf("资产与网络梳理 · 任务 #%s", t.ID)
	legacyTitle2 := fmt.Sprintf("资产梳理 · 任务 #%s", t.ID)
	for _, conversation := range conversations {
		if conversation.AgentKey != "asset_mapper" || (conversation.Title != title && conversation.Title != legacyTitle1 && conversation.Title != legacyTitle2) {
			continue
		}
		busyKey := s.convBusyKey(conversation.ID)
		s.chatMu.Lock()
		running := s.chatBusy[busyKey]
		s.chatMu.Unlock()
		// A completed conversation is historical evidence, not an active run.
		// Keep looking so a newer run is not hidden by an older one, and avoid
		// making the client poll a completed conversation after page reload.
		if running {
			writeJSON(w, http.StatusOK, map[string]any{"running": true, "conversation_id": conversation.ID})
			return
		}
	}
	writeJSON(w, http.StatusOK, map[string]any{"running": false})
}
