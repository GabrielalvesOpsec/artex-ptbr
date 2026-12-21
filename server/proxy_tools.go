package server

import (
	"context"
	"encoding/json"
	"fmt"
	"log"
	"strconv"
	"strings"

	actool "github.com/Autumn-27/norma/tool"
)

func parseTaskIDArg(raw json.RawMessage) string {
	if len(raw) == 0 {
		return ""
	}
	var s string
	if json.Unmarshal(raw, &s) == nil {
		return strings.TrimSpace(strings.TrimPrefix(strings.TrimSpace(s), "#"))
	}
	var n int64
	if json.Unmarshal(raw, &n) == nil && n > 0 {
		return strconv.FormatInt(n, 10)
	}
	return ""
}

func (s *Server) toolListProxyPool() actool.CoreTool {
	return roTool("list_proxy_pool",
		"Consulta o proxy de saída global atual, a lista de nós do pool de proxies (incluindo ID, nome, integridade e IP de saída) e todas as rotas de proxy personalizadas dos contêineres de tarefa/sessão.",
		objSchema(map[string]any{}),
		func(context.Context, json.RawMessage) (actool.Result, error) {
			entries, activeID, _ := s.m.ProxyPoolSnapshot()
			rt := s.ensureRouteRuntime()
			rt.mu.RLock()
			routesCopy := make([]ContainerProxyRoute, 0, len(rt.routes))
			for _, r := range rt.routes {
				routesCopy = append(routesCopy, r)
			}
			rt.mu.RUnlock()

			globalRaw := strings.TrimSpace(s.m.GlobalProxy())
			globalDisplay := "direct"
			if globalRaw != "" {
				globalDisplay = maskSecrets(globalRaw)
			}
			routes := make([]map[string]any, 0, len(routesCopy))
			for _, r := range routesCopy {
				cp := r
				eff, _ := s.effectiveProxyDisplay(&cp)
				routes = append(routes, map[string]any{
					"scope":           r.Scope,
					"owner_id":        r.OwnerID,
					"mode":            r.Mode,
					"proxy_pool_id":   r.ProxyPoolID,
					"proxy_url":       maskSecrets(r.ProxyURL),
					"effective_proxy": eff,
					"note":            r.Note,
					"updated_at":      r.UpdatedAt,
				})
			}
			return jsonResult(map[string]any{
				"global_proxy":   globalDisplay,
				"active_pool_id": activeID,
				"entries":        entries,
				"routes":         routes,
			})
		})
}

func (s *Server) toolSetTaskProxy() actool.CoreTool {
	return wrTool("set_task_proxy",
		"Configura o proxy de saída ou o pool de proxies do contêiner sandbox da tarefa especificada (salva e aplica imediatamente ao gateway transparente e ao proxy de captura).\n"+
			"- mode=pool: usa rotação automática do pool de proxies (acompanha o nó saudável ativo)\n"+
			"- mode=proxy: vincula um nó específico do pool (informe proxy_pool_id por ID ou nome) ou um proxy personalizado (informe proxy_url)\n"+
			"- mode=direct: força conexão direta (ignora o proxy global/pool de proxies)\n"+
			"- mode=inherit: volta a herdar a configuração global de proxy de saída",
		objSchema(map[string]any{
			"task_id":       strParam("ID da tarefa alvo (ex.: \"5\")"),
			"mode":          map[string]any{"type": "string", "enum": []string{"inherit", "direct", "pool", "proxy"}, "description": "Modo de proxy: pool=rotação automática do pool, proxy=nó específico ou URL personalizada, direct=conexão direta, inherit=herdar global"},
			"proxy_pool_id": strParam("Opcional (com mode=proxy): ID ou nome do nó do pool de proxies; consulte com list_proxy_pool"),
			"proxy_url":     strParam("Opcional (com mode=proxy e sem proxy_pool_id): URL de proxy personalizada, ex.: socks5://host:1080 ou http://user:pass@host:8080"),
			"note":          strParam("Opcional: observação da rota"),
		}, "task_id", "mode"),
		func(_ context.Context, in json.RawMessage) (actool.Result, error) {
			var a struct {
				TaskID      json.RawMessage `json:"task_id"`
				Mode        string          `json:"mode"`
				ProxyPoolID string          `json:"proxy_pool_id"`
				ProxyURL    string          `json:"proxy_url"`
				Note        string          `json:"note"`
			}
			if err := json.Unmarshal(in, &a); err != nil {
				return actool.Errorf("parâmetros inválidos: " + err.Error()), nil
			}
			taskID := parseTaskIDArg(a.TaskID)
			if taskID == "" {
				return actool.Errorf("task_id não pode ficar vazio"), nil
			}
			t, ok := s.m.Task(taskID)
			if !ok {
				return actool.Errorf(fmt.Sprintf("tarefa #%s não encontrada", taskID)), nil
			}
			mode := strings.ToLower(strings.TrimSpace(a.Mode))
			if mode == "" {
				if strings.TrimSpace(a.ProxyPoolID) != "" || strings.TrimSpace(a.ProxyURL) != "" {
					mode = "proxy"
				} else {
					return actool.Errorf("mode não pode ficar vazio"), nil
				}
			}
			route, err := s.setContainerProxyRoute("task", t.ID, ProxyRouteInput{
				Mode:        mode,
				ProxyPoolID: a.ProxyPoolID,
				ProxyURL:    a.ProxyURL,
				Note:        a.Note,
			})
			if err != nil {
				return actool.Errorf("falha ao configurar proxy da tarefa: " + err.Error()), nil
			}
			view, globalDisplay := s.containerProxyRouteView("task", t.ID)
			return jsonResult(map[string]any{
				"task_id":         t.ID,
				"task_name":       t.lifecycleSnapshot().Name,
				"scope":           route.Scope,
				"owner_id":        route.OwnerID,
				"mode":            view.Mode,
				"proxy_pool_id":   view.ProxyPoolID,
				"proxy_url":       view.ProxyURL,
				"effective_proxy": view.EffectiveProxy,
				"global_proxy":    globalDisplay,
				"note":            view.Note,
			})
		})
}

// seedProxyToolBindings adds list_proxy_pool and set_task_proxy bindings ONCE
// on existing DBs so chat agents can manage task proxies immediately.
func (s *Server) seedProxyToolBindings() {
	const flag = "proxy_tool_bindings_v1"
	if v, _, _ := s.m.pg.GetSetting(flag); v == "true" {
		return
	}
	for _, agentKey := range []string{"auto", "mainagent", "pentest"} {
		if err := s.m.pg.AddAgentToToolBinding(agentKey, []string{"list_proxy_pool", "set_task_proxy"}); err != nil {
			log.Printf("[%s] falha ao vincular ferramentas padrão de proxy: %v", agentKey, err)
			return
		}
	}
	_ = s.m.pg.SetSetting(flag, "true")
}
