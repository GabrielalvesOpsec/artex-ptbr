package server

import (
	"context"
	"encoding/json"
	"fmt"
	"log"
	"strconv"
	"strings"
	"time"

	"github.com/Autumn-27/artex/agent"
	"github.com/Autumn-27/artex/db"
	"github.com/Autumn-27/artex/intercept"
	"github.com/Autumn-27/norma/permission"
	actool "github.com/Autumn-27/norma/tool"
)

// jsonResult marshals v to a JSON tool result.
func jsonResult(v any) (actool.Result, error) {
	b, err := json.Marshal(v)
	if err != nil {
		return actool.Errorf(err.Error()), nil
	}
	return actool.Text(string(b)), nil
}

// 本文件实现 P2「跨任务编排工具集」(docs/跑分编排 §2 P2)。这些是 host 工具——需要
// 访问 Manager(任意任务的 Store)、Engine(暂停)、以及建任务流程,所以住在 server 层。
// 读类工具把「现有 per-task 工具」重定向到目标任务的 store 上跑(建一个临时 ToolSet
// 并 Call 其对应工具),从而复用完全相同的逻辑;控制类(spawn/pause)直接调 Manager/Engine。
// 它们像流量工具一样 seed 进 tools 表、按 agent 绑定(只绑给编排 agent 才可见)。

// hostTools is the runtime host-tool provider fed to ToolAugment: traffic tools
// (gated by capture) + cross-task orchestration tools + user-defined custom tools.
// The second return is the names of custom tools flagged `deferred` (schema
// withheld, routed via SearchExtraTools/ExecuteExtraTool). Per-agent binding still
// decides who actually sees any of them.
//
//nolint:unused // used as the hostTools provider in wireAgentAugment
func (s *Server) hostTools() ([]actool.CoreTool, map[string][]string) {
	tools := append(s.m.HostTools(), s.orchestrationTools()...)
	tools = append(tools, s.findingRetestTools()...)
	tools = append(tools, s.platformTools()...) // 平台操作工具(建改 skill/工具/MCP，给 Auto 用)
	custom, err := s.customTools()
	if err != nil {
		log.Printf("[custom-tool] falha ao carregar: %v", err)
		return tools, nil
	}
	tools = append(tools, custom...)
	// deferred custom tools → name -> its bound agent keys. ToolAugment turns a
	// name into a deferred entry only for agents it's actually bound to (so we don't
	// advertise a tool the per-agent binding will drop from the callable set).
	deferred := map[string][]string{}
	rows, _ := s.m.pg.ListCustomTools()
	for _, t := range rows {
		if t.Deferred && t.Enabled {
			deferred[t.Key] = t.Agents
		}
	}
	return tools, deferred
}

// orchestrationTools returns the cross-task tool set. Bound per-agent via the
// tools table (default: no binding — opt-in for orchestration agents).
func (s *Server) orchestrationTools() []actool.CoreTool {
	return append([]actool.CoreTool{
		s.toolListTasks(),
		s.toolListLLMProfiles(),
		s.toolSpawnTask(),
		s.toolPauseTask(),
		s.toolResumeTask(),
		s.toolGetTaskGraph(),
		s.toolListTaskFindings(),
		s.toolAddHint(),
		s.toolSetTaskGoals(),
		s.toolAddTaskIntent(),
		s.toolGetWorkerTrace(),
		s.toolListWorkerTraces(),
		s.toolSearchWorkerTraces(),
		s.toolGetTaskNodeDetail(),
		s.toolReadTaskFile(),
		s.toolUpdateFindingReport(),
		s.toolGetFindingTraffic(),
		s.toolBindFindingTraffic(),
		s.toolListProxyPool(),
		s.toolSetTaskProxy(),
		s.toolListTaskSchedules(),
		s.toolCreateTaskSchedule(),
		s.toolUpdateTaskSchedule(),
		s.toolDeleteTaskSchedule(),
	}, s.findingCaseTools()...)
}

// --- schema helpers ---

func strParam(desc string) map[string]any {
	return map[string]any{"type": "string", "description": desc}
}

// parseProfileID reads an LLM profile id from a tool arg that may arrive as a JSON
// number (5) or a numeric string ("5"); returns 0 when absent/unparseable.
func parseProfileID(raw json.RawMessage) int64 {
	if len(raw) == 0 {
		return 0
	}
	var n int64
	if json.Unmarshal(raw, &n) == nil {
		return n
	}
	var str string
	if json.Unmarshal(raw, &str) == nil {
		v, _ := strconv.ParseInt(strings.TrimSpace(str), 10, 64)
		return v
	}
	return 0
}

func objSchema(props map[string]any, required ...string) map[string]any {
	m := map[string]any{"type": "object", "properties": props}
	if len(required) > 0 {
		req := make([]any, len(required))
		for i, r := range required {
			req[i] = r
		}
		m["required"] = req
	}
	return m
}

func roTool(name, desc string, schema map[string]any, run func(context.Context, json.RawMessage) (actool.Result, error)) actool.CoreTool {
	return actool.Build(actool.Spec{
		Name: name, Description: desc, Schema: schema,
		ReadOnly:   func(json.RawMessage) bool { return true },
		Concurrent: func(json.RawMessage) bool { return true },
		Permissions: func(context.Context, json.RawMessage, permission.Context) permission.Decision {
			return permission.Allowed()
		},
		Run: func(ctx context.Context, in json.RawMessage, _ *actool.ToolContext) (actool.Result, error) {
			return run(ctx, in)
		},
	})
}

func wrTool(name, desc string, schema map[string]any, run func(context.Context, json.RawMessage) (actool.Result, error)) actool.CoreTool {
	return actool.Build(actool.Spec{
		Name: name, Description: desc, Schema: schema,
		Permissions: func(context.Context, json.RawMessage, permission.Context) permission.Decision {
			return permission.Allowed()
		},
		Run: func(ctx context.Context, in json.RawMessage, _ *actool.ToolContext) (actool.Result, error) {
			return run(ctx, in)
		},
	})
}

// delegateToTask resolves the `task_id` in the input, builds a ToolSet bound to
// that task's store, strips task_id, and calls the chosen per-task tool — so the
// cross-task read reuses the exact in-task logic against another task.
func (s *Server) lookupTask(raw string) (*Task, bool) {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" {
		return nil, false
	}
	if t, ok := s.m.Task(trimmed); ok {
		return t, true
	}
	if id, ok := canonicalTaskID(trimmed); ok {
		return s.m.Task(id)
	}
	return nil, false
}

func (s *Server) delegateToTask(ctx context.Context, in json.RawMessage, pick func(*agent.ToolSet) actool.CoreTool) (actool.Result, error) {
	var head struct {
		TaskID string `json:"task_id"`
	}
	_ = json.Unmarshal(in, &head)
	if strings.TrimSpace(head.TaskID) == "" {
		return actool.Errorf("task_id é obrigatório"), nil
	}
	t, ok := s.lookupTask(head.TaskID)
	if !ok {
		return actool.Errorf("tarefa não encontrada: " + head.TaskID), nil
	}
	if s.engine != nil {
		if !s.engine.beginTaskOperation(t.ID) {
			return actool.Errorf("a tarefa está sendo excluída e não pode ser operada: " + t.ID), nil
		}
		defer s.engine.decInflight(t.ID)
	}
	var m map[string]json.RawMessage
	_ = json.Unmarshal(in, &m)
	delete(m, "task_id")
	inner, _ := json.Marshal(m)
	tsx := agent.NewToolSet(t.Store, "orchestrator")
	if taskIDInt, err := strconv.ParseInt(t.ID, 10, 64); err == nil && taskIDInt > 0 {
		tsx.SetTaskID(taskIDInt)
	}
	if s.m.Assets() != nil {
		tsx.SetAssetStore(s.m.Assets(), s.m.Assets().Companies())
	}
	tsx.SetNotify(t.Notify)                  // 通用唤醒（无专用回调的写操作走它；读工具为 no-op）
	tsx.SetResumeTask(func() { s.reviveTask(t) }) // set_task_goals / add_task_intent → 把已完成/暂停的任务拉回 running
	tsx.SetNotifyGoal(t.NotifyGoal)          // set_task_goals → 记一条「人新增了 N 个目标：…」触发并唤醒 planner
	tsx.SetNotifyHint(t.NotifyHint)          // add_hint → 记一条「人新增了 N 条战略提示：…」触发并唤醒 planner
	return pick(tsx).Call(ctx, inner, nil)
}

// --- tools ---

func (s *Server) toolListTasks() actool.CoreTool {
	return roTool("list_tasks",
		"Lista todas as tarefas (id/descrição/objetivo/status/tempo de execução/tarefa pai/configuração de LLM), usada pelo agente de orquestração para ter visão geral, identificar tarefas travadas há muito tempo e ver qual LLM cada uma usa. O tempo de execução acumula apenas o tempo real ativo, excluindo pausas, fila e estado final. llm_profile: nome da configuração usada pelo planner/worker da tarefa; (configuração ativa) indica que segue a configuração global ativa.",
		objSchema(map[string]any{}),
		func(context.Context, json.RawMessage) (actool.Result, error) {
			// id -> name to resolve each task's pinned LLM profile.
			profName := map[int64]string{}
			if profs, err := s.m.pg.ListProfiles(); err == nil {
				for _, p := range profs {
					profName[p.ID] = p.Name
				}
			}
			out := make([]map[string]any, 0)
			for _, t := range s.m.List() {
				status := s.deriveTaskStatus(t)
				lifecycle := t.lifecycleSnapshot()
				dur := taskRunSeconds(lifecycle.ActiveRunSeconds, lifecycle.RunSegmentStartedAt, time.Now().Unix(), status, lifecycle.Paused, lifecycle.Queued)
				row := map[string]any{"id": t.ID, "description": t.Description, "goal": t.Goal, "status": status, "run_seconds": dur}
				if t.ParentRef != "" {
					row["parent_ref"] = t.ParentRef
				}
				llmState := t.llmStateSnapshot()
				if llmState.ProfileID == nil {
					row["llm_profile"] = "(configuração ativa)"
				} else if n, ok := profName[*llmState.ProfileID]; ok {
					row["llm_profile"] = n
				} else {
					row["llm_profile"] = fmt.Sprintf("#%d (excluída)", *llmState.ProfileID)
				}
				out = append(out, row)
			}
			return jsonResult(out)
		})
}

// toolListLLMProfiles lists the available LLM profiles (name/model/active) so an
// orchestration agent can pick one for spawn_task's llm_profile. Never leaks keys.
func (s *Server) toolListLLMProfiles() actool.CoreTool {
	return roTool("list_llm_profiles",
		"Lista as configurações de LLM (profiles) disponíveis: id, nome, modelo, formato e se é a configuração ativa atual. Use o id no parâmetro llm_profile_id de spawn_task para atribuir um LLM dedicado a uma subtarefa (por exemplo, modelo econômico para reconhecimento e modelo mais capaz para exploração). Não inclui API Key.",
		objSchema(map[string]any{}),
		func(context.Context, json.RawMessage) (actool.Result, error) {
			profs, err := s.m.pg.ListProfiles()
			if err != nil {
				return actool.Errorf(err.Error()), nil
			}
			out := make([]map[string]any, 0, len(profs))
			for _, p := range profs {
				out = append(out, map[string]any{
					"id": p.ID, "name": p.Name, "model": p.Model, "format": p.Format, "is_active": p.IsDefault,
				})
			}
			return jsonResult(map[string]any{"profiles": out})
		})
}

func (s *Server) toolSpawnTask() actool.CoreTool {
	return wrTool("spawn_task",
		"Cria uma nova subtarefa e inicia o motor de exploração, retornando task_id. Usada para delegar uma demanda (como um desafio/alvo) em uma tarefa independente. parent_ref é opcional: informe o id da tarefa pai associada à orquestração atual para manter o vínculo pai-filho.",
		objSchema(map[string]any{
			"description":            strParam("Descrição da tarefa (título curto)"),
			"goal":                   strParam("Objetivo da tarefa (o que deve ser alcançado)"),
			"parent_ref":             strParam("Opcional: id da tarefa pai (vínculo pai-filho)"),
			"source_task_ids":        map[string]any{"type": "array", "items": map[string]any{"type": "string"}, "description": fmt.Sprintf("Opcional: lista de IDs de tarefas de origem para herança somente leitura (máximo %d). A subtarefa pode referenciar em modo somente leitura ativos/conclusões já descobertos nessas tarefas como ponto de partida; diferentemente de parent_ref (apenas ponteiro pai-filho), isto realiza herança de conteúdo.", db.MaxTaskSourceCount)},
			"llm_profile_id":         map[string]any{"type": "integer", "description": "Opcional: id da configuração de LLM para planner/worker desta subtarefa (veja list_llm_profiles); se omitido, herda da tarefa pai ou recorre à configuração global ativa"},
			"no_result_seconds":      map[string]any{"type": "integer", "description": "Opcional: verifica uma única vez após acumular estes segundos de execução real e interrompe se o número mínimo de achados qualificados não for atingido. 0=desativado, valor positivo mínimo de 60 segundos; pausas e fila não entram na contagem"},
			"no_result_min_findings": map[string]any{"type": "integer", "description": "Número mínimo de achados independentes para interrupção por ausência de resultados; padrão 1; falsos positivos não contam"},
			"no_result_min_severity": map[string]any{"type": "string", "enum": []string{"", "low", "medium", "high", "critical"}, "description": "Severidade mínima de achado contabilizada (ou superior); vazio=qualquer"},
			"timeout_seconds":        map[string]any{"type": "integer", "description": "Opcional: timeout da tarefa em segundos. Ao vencer, inicia encerramento gracioso e entra no estado final timeout; vazio ou 0 = sem limite"},
			"plan_heartbeat_seconds": map[string]any{"type": "integer", "description": "Opcional: intervalo de heartbeat do planner em segundos. Quando decorrer este tempo desde o fim da última rodada de planejamento/início da tarefa sem novos disparos, aciona uma rodada de planejamento (evita deadlock e desperta supervisão dos workers ativos). Vazio ou 0 = padrão 600 (10 min)."},
			"seed_first_intent":      map[string]any{"type": "boolean", "description": "Opcional: pode ser ativado para tarefas simples, emitindo na criação uma intenção inicial (conteúdo=descrição+objetivo) para que o worker comece a testar imediatamente sem aguardar a primeira rodada do planner; padrão false (fluxo padrão: planejar antes de executar)."},
			"attachments":            map[string]any{"type": "array", "items": map[string]any{"type": "string"}, "description": "Opcional: lista de caminhos de arquivos do workspace da conversa atual para copiar ao workspace da nova tarefa (/workspace/uploads/), ex.: [\"uploads/targets.txt\"]."},
			"proxy_mode":             map[string]any{"type": "string", "enum": []string{"inherit", "direct", "pool", "proxy"}, "description": "Opcional: modo de proxy de saída do contêiner da tarefa (inherit=herdar global, direct=conexão direta, pool=rotação automática do pool de proxies, proxy=nó específico ou URL personalizada)"},
			"proxy_pool_id":          strParam("Opcional (quando proxy_mode=proxy): ID ou nome do nó no pool de proxies"),
			"proxy_url":              strParam("Opcional (quando proxy_mode=proxy e proxy_pool_id não for informado): URL de proxy personalizada"),
		}, "description", "goal"),
		func(ctx context.Context, in json.RawMessage) (actool.Result, error) {
			var a struct {
				Description          string          `json:"description"`
				Goal                 string          `json:"goal"`
				ParentRef            string          `json:"parent_ref"`
				SourceTaskIDs        []string        `json:"source_task_ids"`
				LLMProfileID         json.RawMessage `json:"llm_profile_id"`
				NoResultSeconds      int             `json:"no_result_seconds"`
				NoResultMinFindings  int             `json:"no_result_min_findings"`
				NoResultMinSeverity  string          `json:"no_result_min_severity"`
				TimeoutSeconds       int             `json:"timeout_seconds"`
				PlanHeartbeatSeconds int             `json:"plan_heartbeat_seconds"`
				SeedFirstIntent      bool            `json:"seed_first_intent"`
				Attachments          []string        `json:"attachments"`
				ProxyMode            string          `json:"proxy_mode"`
				ProxyPoolID          string          `json:"proxy_pool_id"`
				ProxyURL             string          `json:"proxy_url"`
			}
			if err := json.Unmarshal(in, &a); err != nil {
				return actool.Errorf("parâmetros inválidos: " + err.Error()), nil
			}
			if strings.TrimSpace(a.Description) == "" {
				a.Description = "Tarefa sem título"
			}
			if strings.TrimSpace(a.Goal) == "" {
				return actool.Errorf("goal é obrigatório"), nil
			}
			if a.TimeoutSeconds < 0 {
				a.TimeoutSeconds = 0
			}
			// 只读继承来源任务：数量上限 + 每个 id 有效/去重/存在，校验规则与 HTTP 建任务一致。
			if len(a.SourceTaskIDs) > db.MaxTaskSourceCount {
				return actool.Errorf(fmt.Sprintf("é possível selecionar no máximo %d tarefas de origem", db.MaxTaskSourceCount)), nil
			}
			sourceIDs := make([]int64, 0, len(a.SourceTaskIDs))
			seenSources := map[int64]bool{}
			for _, raw := range a.SourceTaskIDs {
				id, err := strconv.ParseInt(strings.TrimSpace(raw), 10, 64)
				if err != nil || id <= 0 || seenSources[id] {
					return actool.Errorf("id de tarefa de origem inválido ou duplicado"), nil
				}
				if _, ok := s.m.Task(strconv.FormatInt(id, 10)); !ok {
					return actool.Errorf(fmt.Sprintf("tarefa de origem #%d não encontrada", id)), nil
				}
				seenSources[id] = true
				sourceIDs = append(sourceIDs, id)
			}
			// LLM profile resolution: explicit id > inherit parent's pin > active(nil).
			var pin *int64
			if id := parseProfileID(a.LLMProfileID); id > 0 {
				if _, ok := s.loadProfileConfig(id); !ok {
					return actool.Errorf(fmt.Sprintf("a configuração de LLM #%d não existe ou não possui API Key definida", id)), nil
				}
				pin = &id
			} else if a.ParentRef != "" {
				if pt, ok := s.m.Task(a.ParentRef); ok {
					pin = pt.LLMProfileID
				}
			}
			var llmIDs []int64
			if pin != nil {
				llmIDs = []int64{*pin}
			}
			var validatedProxy *ProxyRouteInput
			if strings.TrimSpace(a.ProxyMode) != "" || strings.TrimSpace(a.ProxyPoolID) != "" || strings.TrimSpace(a.ProxyURL) != "" {
				pm := strings.TrimSpace(a.ProxyMode)
				if pm == "" {
					pm = "proxy"
				}
				norm, perr := s.validateAndNormalizeProxyRoute(ProxyRouteInput{
					Mode:        pm,
					ProxyPoolID: a.ProxyPoolID,
					ProxyURL:    a.ProxyURL,
				}, nil)
				if perr != nil {
					return actool.Errorf("configuração de proxy da tarefa inválida: " + perr.Error()), nil
				}
				if norm.Mode != "inherit" {
					validatedProxy = &ProxyRouteInput{
						Mode:        norm.Mode,
						ProxyPoolID: norm.ProxyPoolID,
						ProxyURL:    norm.ProxyURL,
					}
				}
			}
			name := ""
			autoTitleEnabled := s.m.pg.GetBool(db.SettingTaskAutoTitle, false)
			if autoTitleEnabled {
				if err := ctx.Err(); err != nil {
					return actool.Errorf(err.Error()), nil
				}
				active, activeErr := s.m.pg.ActiveProfile()
				if activeErr != nil {
					log.Printf("[auto-title] active profile lookup failed: %v", activeErr)
				} else if active == nil {
					log.Printf("[auto-title] no active profile")
				} else if prov, _, providerOK := s.providerForProfile(active.ID); providerOK {
					titleCtx, cancel := context.WithTimeout(ctx, 20*time.Second)
					defer cancel()
					generated, titleErr := agent.GenerateAutoTitle(titleCtx, prov, a.Description+"\n"+a.Goal)
					if err := ctx.Err(); err != nil {
						return actool.Errorf(err.Error()), nil
					}
					if titleErr == nil {
						name = generated
					} else {
						log.Printf("[auto-title] task title generation failed: %v", titleErr)
					}
				} else {
					log.Printf("[auto-title] task provider unavailable for active profile %d", active.ID)
				}
			}
			if autoTitleEnabled {
				if err := ctx.Err(); err != nil {
					return actool.Errorf(err.Error()), nil
				}
			}
			t, err := s.m.CreateTaskWithOptions(a.Description, a.Goal, db.TaskCreateOptions{
				Name:            name,
				SourceTaskIDs:   sourceIDs,
				LLMProfileIDs:   llmIDs,
				NoResultSeconds: a.NoResultSeconds, NoResultMinFindings: a.NoResultMinFindings, NoResultMinSeverity: a.NoResultMinSeverity,
				TimeoutSeconds:       a.TimeoutSeconds,
				PlanHeartbeatSeconds: a.PlanHeartbeatSeconds,
			})
			if err != nil {
				return actool.Errorf(err.Error()), nil
			}
			if a.ParentRef != "" {
				t.ParentRef = a.ParentRef
				if id, e := strconv.ParseInt(t.ID, 10, 64); e == nil {
					_ = s.m.PG().SetParentRef(id, a.ParentRef)
				}
			}
			if sessID := agent.RunInfoFrom(ctx).SessionID; sessID != "" {
				newDesc, newGoal, copied := transferSessionAttachmentsToTask(s.m.dir, sessID, t.ID, a.Attachments, a.Description, a.Goal)
				if copied > 0 {
					a.Description, a.Goal = newDesc, newGoal
					t.Description, t.Goal = newDesc, newGoal
					if id, e := strconv.ParseInt(t.ID, 10, 64); e == nil && s.m.pg != nil {
						_, _ = s.m.pg.Exec(`UPDATE tasks SET description=$2, goal=$3 WHERE id=$1`, id, newDesc, newGoal)
					}
				}
			}
			if validatedProxy != nil {
				if _, perr := s.setContainerProxyRoute("task", t.ID, *validatedProxy); perr != nil {
					log.Printf("[spawn_task] falha ao aplicar rota de proxy na tarefa #%s: %v", t.ID, perr)
				}
			}
			// 共享的建后流程,与 HTTP 建任务(server.go createTask)复用同一段 launchTask:
			// seed + 后台可见地做目标分解(第0轮/LLM步骤/逐条goal) + engine.Run。
			// seed_first_intent 默认 false(标准先规划再执行);简单任务可开启直接下发一 work 测试。
			s.launchTask(t, a.Description+" "+a.Goal, a.SeedFirstIntent)
			return actool.Text(fmt.Sprintf("task created: %s", t.ID)), nil
		})
}

func (s *Server) toolPauseTask() actool.CoreTool {
	return wrTool("pause_task", "Pausa a tarefa especificada (interrompe os ciclos de planner/worker).",
		objSchema(map[string]any{"task_id": strParam("ID da tarefa a pausar")}, "task_id"),
		func(_ context.Context, in json.RawMessage) (actool.Result, error) {
			var a struct {
				TaskID string `json:"task_id"`
			}
			_ = json.Unmarshal(in, &a)
			t, ok := s.m.Task(a.TaskID)
			if !ok {
				return actool.Errorf("tarefa não encontrada: " + a.TaskID), nil
			}
			if _, err := s.applyTaskControlWithCause(t, "pause", agent.AbortPausedByOrchestrator); err != nil {
				return actool.Errorf(err.Error()), nil
			}
			return actool.Text("task paused: " + a.TaskID), nil
		})
}

func (s *Server) toolResumeTask() actool.CoreTool {
	return wrTool("resume_task",
		"Retoma uma tarefa pausada ou reabre no próprio local uma tarefa finalizada (done/failed/timeout) que ainda tenha objetivos em aberto ou intenções pendentes (open) para continuar executando (preservando o grafo de exploração, achados e frontier existentes, sem criar tarefa duplicada). Quando o usuário pedir para continuar/reabrir uma tarefa existente, prefira esta ferramenta (ou set_task_goals / add_task_intent) em vez de criar uma duplicata com spawn_task.",
		objSchema(map[string]any{"task_id": strParam("ID da tarefa a retomar/reabrir; pode ser omitido na conversa do agente principal dentro da tarefa (usa a tarefa atual por padrão)")}),
		func(ctx context.Context, in json.RawMessage) (actool.Result, error) {
			var a struct {
				TaskID string `json:"task_id"`
			}
			_ = json.Unmarshal(in, &a)
			rawID := strings.TrimSpace(a.TaskID)
			if info := agent.RunInfoFrom(ctx); info.TaskID > 0 {
				curID := strconv.FormatInt(info.TaskID, 10)
				if rawID == "" {
					rawID = curID
				} else if canon, ok := canonicalTaskID(rawID); !ok || canon != curID {
					return actool.Errorf(fmt.Sprintf("no contexto da tarefa #%s só é possível retomar a tarefa atual", curID)), nil
				}
			}
			if rawID == "" {
				return actool.Errorf("task_id é obrigatório"), nil
			}
			t, ok := s.lookupTask(rawID)
			if !ok {
				return actool.Errorf("tarefa não encontrada: " + rawID), nil
			}
			res, err := s.resumeOrReopenTask(t, agent.AbortPausedByOrchestrator)
			if err != nil {
				return actool.Errorf(err.Error()), nil
			}
			return jsonResult(map[string]any{"task_id": t.ID, "status": res.Status, "queued": res.Queued})
		})
}

func (s *Server) toolGetTaskGraph() actool.CoreTool {
	return roTool("get_task_graph", "Lê a visão geral do grafo de exploração da tarefa especificada (igual a graph_overview: contagem de ativos/frontier/achados/cobertura etc.), informando task_id.",
		objSchema(map[string]any{"task_id": strParam("ID da tarefa")}, "task_id"),
		func(ctx context.Context, in json.RawMessage) (actool.Result, error) {
			return s.delegateToTask(ctx, in, (*agent.ToolSet).GraphOverviewTool)
		})
}

func (s *Server) toolListTaskFindings() actool.CoreTool {
	return roTool("list_task_findings", "Lê os achados confirmados da tarefa especificada (incluindo flag/PoC; cada item traz id/task_id/intent_id/vulnclass/severity/resumo/status), informando task_id.",
		objSchema(map[string]any{"task_id": strParam("ID da tarefa")}, "task_id"),
		func(ctx context.Context, in json.RawMessage) (actool.Result, error) {
			return s.delegateToTask(ctx, in, (*agent.ToolSet).ListFindingsTool)
		})
}

func (s *Server) toolAddHint() actool.CoreTool {
	return wrTool("add_task_hint", "Injeta dicas estratégicas na tarefa especificada (o planner da tarefa lerá na próxima rodada de geração de intenções).\n"+
		"★ Prefira envio em lote: coloque várias dicas no array hints em uma única chamada (retorna o array ids com mesmo tamanho e ordem de hints; itens com falha têm id=0); para uma única dica, omita hints e use o campo text no nível raiz.",
		objSchema(map[string]any{
			"task_id":      strParam("ID da tarefa"),
			"hints":        map[string]any{"type": "array", "description": "[Preferencial] Array de dicas; cada item usa os mesmos campos do nível raiz (text/asset_ids/traffic_refs).", "items": objSchema(map[string]any{"text": strParam("Conteúdo da dica"), "asset_ids": map[string]any{"type": "array", "items": map[string]any{"type": "integer"}}, "traffic_refs": agent.HintTrafficSchema()})},
			"text":         strParam("[Única] Conteúdo da dica"),
			"traffic_refs": agent.HintTrafficSchema(),
			"asset_ids":    map[string]any{"type": "array", "items": map[string]any{"type": "integer"}, "description": "IDs de ativos vinculados (opcional, 0/1/vários; IDs de ativos pertencentes a esta tarefa)"},
		}, "task_id"),
		func(ctx context.Context, in json.RawMessage) (actool.Result, error) {
			return s.delegateToTask(ctx, in, (*agent.ToolSet).AddHintTool)
		})
}

func (s *Server) toolSetTaskGoals() actool.CoreTool {
	return wrTool("set_task_goals",
		"Adiciona novos objetivos de exploração (goal) à tarefa especificada, grava no grafo da tarefa e retorna automaticamente tarefas concluídas/pausadas ao estado em execução para continuar planejando e executando (preservando grafo e achados existentes, sem criar nova tarefa).\n"+
			"★ Prefira envio em lote: coloque vários objetivos no array goals em uma única chamada (retorna ids com mesmo tamanho e ordem; itens com falha têm id=0, detalhes em errors); para um único objetivo, omita goals e use o campo text no nível raiz.",
		objSchema(map[string]any{
			"task_id":   strParam("ID da tarefa"),
			"goals":     map[string]any{"type": "array", "description": "[Preferencial] Array de novos objetivos, processados em ordem. Cada item: text (obrigatório, um objetivo final independente e verificável) + vulnclass (opcional).", "items": objSchema(map[string]any{"text": strParam("Um objetivo final independente e verificável"), "vulnclass": strParam("Opcional: classe de vulnerabilidade correspondente, ex.: SQLi/IDOR")}, "text")},
			"text":      strParam("[Único] Um objetivo final independente e verificável"),
			"vulnclass": strParam("[Único] Classe de vulnerabilidade (se definida), ex.: SQLi/IDOR; deixe vazio para objetivos de regra de negócio"),
		}, "task_id"),
		func(ctx context.Context, in json.RawMessage) (actool.Result, error) {
			return s.delegateToTask(ctx, in, (*agent.ToolSet).SetGoalsTool)
		})
}

func (s *Server) toolAddTaskIntent() actool.CoreTool {
	return wrTool("add_task_intent",
		"Despacha diretamente intenções de exploração (intent) para o frontier da tarefa especificada e retorna automaticamente tarefas concluídas/pausadas ao estado em execução para que workers assumam a execução (preservando grafo e achados existentes, sem criar nova tarefa).\n"+
			"★ Prefira envio em lote: coloque várias direções no array intents em uma única chamada (retorna ids com mesmo tamanho e ordem; itens com falha têm id=0, detalhes em errors); para uma única intenção, omita intents e use summary no nível raiz.",
		objSchema(map[string]any{
			"task_id":    strParam("ID da tarefa"),
			"intents":    map[string]any{"type": "array", "description": "[Preferencial] Array de novas direções de exploração; cada item usa os mesmos campos do nível raiz (summary/asset_ids/parent_ids/priority).", "items": objSchema(map[string]any{"summary": strParam("Resumo da direção de exploração"), "asset_ids": map[string]any{"type": "array", "items": map[string]any{"type": "integer"}}, "parent_ids": map[string]any{"type": "array", "items": map[string]any{"type": "integer"}}, "priority": map[string]any{"type": "integer"}}, "summary")},
			"summary":    strParam("[Única] Uma frase descrevendo esta direção de exploração: o que fazer + por quê"),
			"asset_ids":  map[string]any{"type": "array", "items": map[string]any{"type": "integer"}, "description": "IDs dos ativos-alvo (opcional, 0/1/vários)"},
			"parent_ids": map[string]any{"type": "array", "items": map[string]any{"type": "integer"}, "description": "IDs dos nós âncora fact/finding de origem (opcional, 0/1/vários; deixe vazio para nova direção de nível raiz)"},
			"priority":   map[string]any{"type": "integer", "description": "Prioridade de 0 a 10, padrão 5; recomenda-se 8 a 10 para intenções urgentes diretas"},
		}, "task_id"),
		func(ctx context.Context, in json.RawMessage) (actool.Result, error) {
			return s.delegateToTask(ctx, in, (*agent.ToolSet).AddIntentTool)
		})
}

func (s *Server) toolGetWorkerTrace() actool.CoreTool {
	return roTool("get_task_worker_trace",
		"Visualiza o processo de execução de um work (intenção) em uma tarefa: chame get_task_worker_trace(task_id, intent_id) para ver o resumo dos passos; depois informe step_ids=[...] para obter o conteúdo completo daqueles passos (máximo de 5 por chamada; se informar mais, retorna apenas os 5 primeiros).",
		objSchema(map[string]any{
			"task_id":   strParam("ID da tarefa"),
			"intent_id": map[string]any{"type": "integer", "description": "ID da intenção (work dentro desta tarefa)"},
			"step_ids":  map[string]any{"type": "array", "items": map[string]any{"type": "integer"}, "description": "Opcional: IDs dos passos cujo conteúdo completo deseja ler (máximo de 5 por chamada; os excedentes aparecem em omitted_step_ids)"},
		}, "task_id", "intent_id"),
		func(ctx context.Context, in json.RawMessage) (actool.Result, error) {
			return s.delegateToTask(ctx, in, (*agent.ToolSet).GetWorkerTraceTool)
		})
}

func (s *Server) toolListWorkerTraces() actool.CoreTool {
	return roTool("list_task_worker_traces", "Lista quais works (intenções) foram executados na tarefa especificada e a quantidade de passos de cada um, para identificar quais vale inspecionar com get_task_worker_trace.",
		objSchema(map[string]any{"task_id": strParam("ID da tarefa")}, "task_id"),
		func(ctx context.Context, in json.RawMessage) (actool.Result, error) {
			return s.delegateToTask(ctx, in, (*agent.ToolSet).ListWorkerTracesTool)
		})
}

func (s *Server) toolSearchWorkerTraces() actool.CoreTool {
	return roTool("search_task_worker_traces", "Pesquisa por palavra-chave no histórico de execução de todos os works da tarefa especificada (retorna resumo dos passos encontrados + intent_id).",
		objSchema(map[string]any{"task_id": strParam("ID da tarefa"), "q": strParam("Palavra-chave de busca")}, "task_id", "q"),
		func(ctx context.Context, in json.RawMessage) (actool.Result, error) {
			return s.delegateToTask(ctx, in, (*agent.ToolSet).SearchWorkerTracesTool)
		})
}

func (s *Server) toolGetTaskNodeDetail() actool.CoreTool {
	return roTool("get_task_node_detail",
		"Lê o conteúdo completo de um nó do grafo de exploração da tarefa especificada (achado/fato/intenção/objetivo: resumo + detalhes/evidências/PoC). id é o ID do nó de exploração (como retornado por report_finding ou list_task_findings). Use antes de redigir o relatório para obter todas as evidências do achado.",
		objSchema(map[string]any{
			"task_id": strParam("ID da tarefa"),
			"id":      map[string]any{"type": "integer", "description": "ID do nó do grafo de exploração (não o ID do ativo)"},
		}, "task_id", "id"),
		func(ctx context.Context, in json.RawMessage) (actool.Result, error) {
			return s.delegateToTask(ctx, in, (*agent.ToolSet).NodeDetailTool)
		})
}

// toolUpdateFindingReport writes/overwrites a finding's detailed Markdown report.
// finding_id is the id report_finding returned ("finding recorded: <id>", the
// finding node id). The write (SetFindingReportByNodeID) is keyed by node_id and
// task-agnostic, so this host tool needs no task_id / exploration store.
func (s *Server) toolUpdateFindingReport() actool.CoreTool {
	return wrTool("update_finding_report",
		"Grava/atualiza o [relatório detalhado] (Markdown completo, sobrescrevendo o conteúdo anterior) de um achado já registrado. Em finding_id, passe o id retornado por report_finding (o número em \"finding recorded: <id>\"). Recomenda-se que o relatório inclua: resumo da vulnerabilidade, impacto e riscos, passos de reprodução, evidências/PoC e recomendações de correção.",
		objSchema(map[string]any{
			"finding_id":       map[string]any{"type": "integer", "description": "ID do achado alvo (id retornado por report_finding)"},
			"report":           strParam("Texto completo do relatório detalhado em formato Markdown"),
			"evidence_version": map[string]any{"type": "integer", "description": "Versão de evidências (version) retornada por get_finding_traffic; evita que o relatório sobrescreva alterações mais recentes de evidências"},
		}, "finding_id", "report"),
		func(ctx context.Context, in json.RawMessage) (actool.Result, error) {
			var a struct {
				EvidenceVersion *int64          `json:"evidence_version"`
				FindingID       json.RawMessage `json:"finding_id"`
				Report          string          `json:"report"`
			}
			_ = json.Unmarshal(in, &a)
			nodeID := parseProfileID(a.FindingID) // 复用「数字或数字字符串」解析
			if nodeID <= 0 {
				return actool.Errorf("finding_id inválido"), nil
			}
			fid, err := s.m.pg.FindingIDByNodeID(nodeID)
			if err != nil {
				return actool.Errorf(err.Error()), nil
			}
			if fid > 0 {
				if err := s.checkCaseReviewScope(ctx, "update_finding_report", findingCaseRequest{FindingID: json.RawMessage(i64s(fid))}); err != nil {
					return actool.Errorf(err.Error()), nil
				}
				if f, err := s.m.pg.GetFinding(fid); err == nil && f != nil && f.TaskID != nil {
					if err := s.archiveFindingScreenshots(*f.TaskID, a.Report); err != nil {
						return actool.Errorf("falha ao arquivar capturas de tela do relatório: " + err.Error()), nil
					}
				}
				if conversationID := intercept.ConvIDFromContext(ctx); conversationID > 0 {
					if err := s.m.pg.SetFindingReportConversationID(fid, conversationID); err != nil {
						return actool.Errorf("falha ao vincular conversa de relatório: " + err.Error()), nil
					}
				}
			}
			n, err := s.m.pg.SetFindingReportVersionByNodeID(ctx, nodeID, a.Report, a.EvidenceVersion)
			if err != nil {
				return actool.Errorf(err.Error()), nil
			}
			if n == 0 {
				return actool.Errorf(fmt.Sprintf("registro de achado não encontrado para finding_id=%d (registre antes com report_finding)", nodeID)), nil
			}
			return actool.Text(fmt.Sprintf("finding %d report updated (%d chars)", nodeID, len(a.Report))), nil
		})
}

// deriveTaskStatus mirrors listTasks' status derivation for the list_tasks tool.
func (s *Server) deriveTaskStatus(t *Task) string {
	lifecycle := t.lifecycleSnapshot()
	switch {
	case isTerminalStatus(lifecycle.Status):
		return lifecycle.Status
	case lifecycle.Paused || s.engine.IsPaused(t.ID):
		return "paused"
	case s.engine.ReadyFor(t) && s.engine.Started(t.ID):
		return "running"
	}
	return "created"
}

// orchestrationToolSeeds seeds the cross-task tools into the tools table so they
// are bindable per-agent (default: bound to nobody — opt-in for orchestration
// agents). First-insert only, like the traffic seeds.
func defaultOrchestrationToolBindings(name string) json.RawMessage {
	switch {
	case name == "resume_task":
		return json.RawMessage(`["auto","mainagent"]`)
	case name == "list_proxy_pool" || name == "set_task_proxy" ||
		name == "list_task_schedules" || name == "create_task_schedule" ||
		name == "update_task_schedule" || name == "delete_task_schedule":
		return json.RawMessage(`["auto","mainagent","pentest"]`)
	case name == "bind_finding_traffic" || strings.Contains(name, "finding_case") || name == "search_finding_duplicates" || name == "get_finding_record" || name == "merge_finding_records":
		return json.RawMessage(`["reporter"]`)
	default:
		return json.RawMessage(`["auto"]`)
	}
}

func (s *Server) seedOrchestrationTools() {
	// task-op + platform tools default-bind to the built-in Auto agent (它天生用来
	// 操作平台)。SeedTool 首插入生效;老库已 seed 的行由 seedAutoDefaultBindings 补绑。
	autoAgents, _ := json.Marshal([]string{"auto"})
	for _, t := range s.orchestrationTools() {
		schema, _ := json.Marshal(t.InputSchema())
		_ = s.m.PG().SeedTool(t.Name(), t.Description(), schema, defaultOrchestrationToolBindings(t.Name()))
	}
	for _, t := range s.platformTools() {
		schema, _ := json.Marshal(t.InputSchema())
		_ = s.m.PG().SeedTool(t.Name(), t.Description(), schema, autoAgents)
	}
	s.refreshBuiltinToolSchemas()
	s.seedAutoDefaultBindings()
	s.seedTaskReopenBindings()
	s.seedProxyToolBindings()
	s.seedScheduleToolBindings()
	s.seedPlannerDefaultBindings()
	s.seedPlannerListAssetsBinding()
	s.seedCompanyScopeRebind()
	s.seedWorkerReadToolsUnbind() // list_facts/list_companies/list_worker_traces 从 worker 默认解绑(一次性)
	s.seedWorkerReadbackRebind()  // 修复旧迁移误删：把 search_all_worker_traces/get_worker_trace/node_detail 补绑回 worker(一次性)
	s.seedAutoReportFindingBinding()
	s.unbindGoalMetDefault()
	s.reseedGoalsPrompt()             // goals 提示词加入「抽操作约束」步 → 旧库追加一版新默认(一次性)
	s.reseedAutoPrompt()              // auto 提示词加入 resume_task/set_task_goals/add_task_intent 与原地继续原则(一次性)
	s.reseedMainAgentPrompt()         // mainagent 提示词加入 resume_task 引导(一次性)
	s.reseedPlannerPrompt()           // planner 提示词:重写「0 意图」正当理由 + 加量化验收核对(一次性)
	s.reseedWorkerPrompt()            // worker 提示词:加否定结论证据门槛(一次性)
	s.seedReporterAgent()             // 预置「报告撰写」agent + 工具绑定 + finding 触发器(一次性)
	s.upgradeReporterTriggerMessage() // 老库补迁移:让 reporter 回传 evidence_version(一次性)
	s.migrateReporterWorkflow()       // 修复旧库残留的 reproduction 工具/提示词绑定
	if s.m.pg.GetBool(settingBrowserScreenshot, defaultBrowserScreenshot) {
		// Re-apply the opt-in after startup seeding so an existing database gets
		// both reporter visibility and the repaired Playwright launch arguments.
		if err := s.setReporterBrowserScreenshotVisibility(true); err != nil {
			log.Printf("[reporter] falha ao sincronizar configuração inicial do MCP de captura de tela: %v", err)
		}
	}
	s.seedFindingTrafficTools() // 增加可选证据参数及只读证据工具，保留用户配置
	s.seedFindingWorkflowTools()
	s.seedFindingCaseTools()
	// 注：pentest 的默认工具绑定无需迁移——BuiltinToolSeeds 在全新初始化时就把
	// list_assets/insert_assets/report_finding/list_findings/list_companies 连同
	// pentest 一起 seed 好了（项目尚无旧库，不做迁移）。
}

// migrateReporterWorkflow repairs databases created by the short-lived
// structured-reproduction reporter. That workflow referenced
// update_finding_reproduction, which is no longer a runtime tool; leaving the
// old prompt/trigger in place makes a newly reported vulnerability fail after
// all evidence has already been collected. User-authored reporter prompts are
// preserved unless they contain the removed tool contract.
func (s *Server) migrateReporterWorkflow() {
	const flag = "reporter_workflow_markdown_v2"
	if v, _, _ := s.m.pg.GetSetting(flag); v == "true" {
		return
	}
	defer func() { _ = s.m.pg.SetSetting(flag, "true") }()

	reporter, err := s.m.pg.GetAgentByKey("reporter")
	if err != nil || reporter == nil {
		return
	}
	if current, err := s.m.pg.CurrentPrompt(reporter.ID); err == nil &&
		(strings.Contains(current, "update_finding_reproduction") || strings.Contains(current, "漏洞步骤编写 agent")) {
		if _, err := s.m.pg.ResetPromptToDefault(reporter.ID, agent.ReporterDefaultPrompt); err != nil {
			log.Printf("[reporter] falha ao migrar prompt legado: %v", err)
		} else {
			log.Printf("[reporter] prompt legado de passos de reprodução migrado para fluxo de relatório Markdown")
		}
	}

	// 只补齐当前报告流程需要的绑定，不覆盖管理员已有的其它配置。
	_ = s.m.pg.AddAgentToToolBinding("reporter", []string{
		"update_finding_report", "get_finding_traffic", "bind_finding_traffic",
		"get_task_node_detail", "list_task_findings", "get_task_worker_trace",
		"list_task_worker_traces", "search_task_worker_traces", "get_task_graph",
	})
	// 旧行保留在工具目录里供历史审计，但不能继续被运行时广告或调用。
	if _, err := s.m.pg.Exec(`UPDATE tools SET enabled=false, updated_at=now() WHERE key='update_finding_reproduction' AND system`); err != nil {
		log.Printf("[reporter] falha ao desativar ferramenta legada reproduction: %v", err)
	}

	triggers, err := s.m.pg.ListTriggersFor("reporter")
	if err != nil {
		log.Printf("[reporter] falha ao ler gatilhos: %v", err)
		return
	}
	for _, t := range triggers {
		if !t.OnToolCall || !strings.Contains(t.ToolCallMessage, "update_finding_reproduction") {
			continue
		}
		t.ToolCallMessage = reporterToolCallMessage
		if err := s.m.pg.UpdateTrigger(t); err != nil {
			log.Printf("[reporter] falha ao migrar gatilho legado: %v", err)
			continue
		}
		log.Printf("[reporter] gatilho legado reproduction migrado para fluxo de gravação de relatório")
	}
}

// refreshBuiltinToolSchemas propagates code schema/description changes on the
// orchestration + platform tools into already-seeded rows ONCE per version flag —
// SeedTool is first-insert-only, so a new param (e.g. spawn_task 的 llm_profile) never
// reaches an old DB otherwise. Preserves each tool's agent binding + enabled flag.
// Bump the flag whenever these tools' schemas/descriptions change in code.
func (s *Server) refreshBuiltinToolSchemas() {
	const flag = "tool_schema_refresh_v11_schedule_tools"
	if v, _, _ := s.m.pg.GetSetting(flag); v == "true" {
		return
	}
	tools := append(s.orchestrationTools(), s.platformTools()...)
	for _, t := range tools {
		schema, _ := json.Marshal(t.InputSchema())
		if err := s.m.pg.RefreshToolDefaults(t.Name(), t.Description(), schema); err != nil {
			log.Printf("[tools] refresh %s schema failed: %v", t.Name(), err)
		}
	}
	// 同时把部分内置 agent 工具刷成代码默认：
	//   - goal_met：旧库 seed 的描述带“结束本轮规划”的误导，会让 planner 把它当成
	//     “结束空轮”的手段、刚开跑就误判整个任务完成。
	//   - insert_assets：新增 related 入参(标记资产是否与当前任务相关、决定是否入覆盖度)，
	//     SeedTool 首插入only，旧库已 seed 的 schema 否则收不到这个新参数。
	//   - list_facts：改为分页，新增 limit/before/q 入参；旧库已 seed 的空 schema 否则
	//     在工具管理页显示「无参数」，模型也拿不到这几个参数说明。
	refreshBuiltin := map[string]bool{"goal_met": true, "insert_assets": true, "list_facts": true}
	for _, sd := range agent.BuiltinToolSeeds() {
		if !refreshBuiltin[sd.Key] {
			continue
		}
		schema, _ := json.Marshal(sd.Schema)
		if err := s.m.pg.RefreshToolDefaults(sd.Key, sd.Desc, schema); err != nil {
			log.Printf("[tools] refresh %s desc failed: %v", sd.Key, err)
		}
	}
	_ = s.m.pg.SetSetting(flag, "true")
	log.Printf("[tools] schemas das ferramentas de orchestration/platform atualizados para o padrão do código (única vez)")
}

// unbindGoalMetDefault removes goal_met's default "planner" binding ONCE (guarded by
// a settings flag), so existing DBs match the new default of NO agent. goal_met bypasses
// per-goal prove_goal to declare the whole task done — powerful/risky and redundant with
// the prove_goal→auto-complete path — so it ships unbound; users can re-bind it per agent
// in the UI. A user's own binding to another agent is untouched (we only strip planner).
func (s *Server) unbindGoalMetDefault() {
	const flag = "goal_met_unbind_default_v1"
	if v, _, _ := s.m.pg.GetSetting(flag); v == "true" {
		return
	}
	if err := s.m.pg.RemoveAgentFromTool("planner", "goal_met"); err != nil {
		log.Printf("[tools] falha ao desvincular goal_met de planner: %v", err)
		return
	}
	_ = s.m.pg.SetSetting(flag, "true")
}

// reseedGoalsPrompt 把 goals 目标拆解器的提示词刷成【当前代码默认】——因为默认正文新增了
// 「先抽操作约束(set_constraints)再拆目标」这一步,而 SeedPromptIfEmpty 首插入only,旧库
// 已有的 version 1 收不到这步。这里用版本管理【追加一个新版本】并切过去(ResetPromptToDefault),
// 旧的版本仍保留在历史里,用户若自定义过可从版本记录找回。settings flag 守卫 → 只做一次;
// 以后默认再变就 bump 这个 flag。全新库无需处理(SeedPromptIfEmpty 已 seed 最新默认)。
func (s *Server) reseedGoalsPrompt() {
	const flag = "goals_prompt_constraint_step_v1"
	if v, _, _ := s.m.pg.GetSetting(flag); v == "true" {
		return
	}
	defer func() { _ = s.m.pg.SetSetting(flag, "true") }() // 无论成功与否只尝试一次
	a, err := s.m.pg.GetAgentByKey("goals")
	if err != nil || a == nil {
		return // 全新库尚未建 agent 行时,seedPrompts 会直接 seed 最新默认,无需此迁移
	}
	tmpl := agent.BuiltinPromptSeeds()["goals"]
	if tmpl == "" {
		return
	}
	// 全新库 seedPrompts 已 seed 最新默认 → 当前版本已等于代码默认,不必再追加重复版本。
	if cur, err := s.m.pg.CurrentPrompt(a.ID); err == nil && cur == tmpl {
		return
	}
	if _, err := s.m.pg.ResetPromptToDefault(a.ID, tmpl); err != nil {
		log.Printf("[prompts] falha ao regravar prompt padrão de goals: %v", err)
		return
	}
	log.Printf("[prompts] nova versão padrão do prompt de goals adicionada (etapa de extração de restrições, única vez)")
}

// reseedMainAgentPrompt 把 mainagent 提示词刷成【当前代码默认】——默认正文新增了「目标全部
// 达成后 add_intent 直投意图时,反问人是否登记为正式目标」这段引导,而 SeedPromptIfEmpty 首插入
// only,旧库已有版本收不到。用版本管理【追加一个新版本】并切过去(ResetPromptToDefault),旧版本仍
// 保留在历史里,用户若自定义过可从版本记录找回。settings flag 守卫 → 只做一次。全新库无需处理
// (SeedPromptIfEmpty 已 seed 最新默认)。与 reseedGoalsPrompt 完全同构。
func (s *Server) reseedMainAgentPrompt() {
	const flag = "mainagent_prompt_task_reopen_v2"
	if v, _, _ := s.m.pg.GetSetting(flag); v == "true" {
		return
	}
	defer func() { _ = s.m.pg.SetSetting(flag, "true") }() // 无论成功与否只尝试一次
	a, err := s.m.pg.GetAgentByKey("mainagent")
	if err != nil || a == nil {
		return // 全新库尚未建 agent 行时,seedPrompts 会直接 seed 最新默认,无需此迁移
	}
	tmpl := agent.BuiltinPromptSeeds()["mainagent"]
	if tmpl == "" {
		return
	}
	// 全新库 seedPrompts 已 seed 最新默认 → 当前版本已等于代码默认,不必再追加重复版本。
	if cur, err := s.m.pg.CurrentPrompt(a.ID); err == nil && cur == tmpl {
		return
	}
	if _, err := s.m.pg.ResetPromptToDefault(a.ID, tmpl); err != nil {
		log.Printf("[prompts] falha ao regravar prompt padrão de mainagent: %v", err)
		return
	}
	log.Printf("[prompts] nova versão padrão do prompt de mainagent adicionada (confirmação de novo objetivo após conclusão, única vez)")
}

// reseedAutoPrompt 把 auto 提示词刷成【当前代码默认】——加入 resume_task /
// set_task_goals / add_task_intent 以及「原地继续优先于新建任务」原则。
func (s *Server) reseedAutoPrompt() {
	const flag = "auto_prompt_task_reopen_v1"
	if v, _, _ := s.m.pg.GetSetting(flag); v == "true" {
		return
	}
	defer func() { _ = s.m.pg.SetSetting(flag, "true") }()
	a, err := s.m.pg.GetAgentByKey("auto")
	if err != nil || a == nil {
		return
	}
	tmpl := agent.BuiltinPromptSeeds()["auto"]
	if tmpl == "" {
		return
	}
	if cur, err := s.m.pg.CurrentPrompt(a.ID); err == nil && cur == tmpl {
		return
	}
	if _, err := s.m.pg.ResetPromptToDefault(a.ID, tmpl); err != nil {
		log.Printf("[prompts] falha ao regravar prompt padrão de auto: %v", err)
		return
	}
	log.Printf("[prompts] nova versão padrão do prompt de auto adicionada (resume_task/set_task_goals/add_task_intent, única vez)")
}

// reseedPlannerPrompt 把 planner 提示词刷成【当前代码默认】——默认正文做了精简重构,并把「克制」降级为
// 仅去重、新增「深度优先于覆盖度」「硬底线:目标未达成且无在跑意图必须产出」、给否定结论复核加上界。
// 每次默认有实质变更就 bump 下面的 flag(当前 v2)让存量旧库再刷一次。SeedPromptIfEmpty 首插入only,旧库已有版本收不到,故用版本管理
// 【追加一个新版本】并切过去(ResetPromptToDefault),旧版本仍保留在历史里,用户若自定义过可从版本记录
// 找回。settings flag 守卫 → 只做一次。全新库无需处理(SeedPromptIfEmpty 已 seed 最新默认)。与
// reseedGoalsPrompt 完全同构。
func (s *Server) reseedPlannerPrompt() {
	const flag = "planner_prompt_compact_realistic_v2"
	if v, _, _ := s.m.pg.GetSetting(flag); v == "true" {
		return
	}
	defer func() { _ = s.m.pg.SetSetting(flag, "true") }() // 无论成功与否只尝试一次
	a, err := s.m.pg.GetAgentByKey("planner")
	if err != nil || a == nil {
		return // 全新库尚未建 agent 行时,seedPrompts 会直接 seed 最新默认,无需此迁移
	}
	tmpl := agent.BuiltinPromptSeeds()["planner"]
	if tmpl == "" {
		return
	}
	// 全新库 seedPrompts 已 seed 最新默认 → 当前版本已等于代码默认,不必再追加重复版本。
	if cur, err := s.m.pg.CurrentPrompt(a.ID); err == nil && cur == tmpl {
		return
	}
	if _, err := s.m.pg.ResetPromptToDefault(a.ID, tmpl); err != nil {
		log.Printf("[prompts] falha ao regravar prompt padrão de planner: %v", err)
		return
	}
	log.Printf("[prompts] nova versão padrão do prompt de planner adicionada (refatoração compacta + profundidade prioritária, única vez)")
}

// reseedWorkerPrompt 把 worker 提示词刷成【当前代码默认】——默认正文 record_fact 段删掉了「否定类结论
// 写观察+试探性读法」整句、并把 confidence(observed/inferred)与「是否穷尽本意图手段」解耦(这些易误导规划者),
// 同时把 facts 数组分条收紧为「彼此完全独立、无法归并」的极少数例外。bump flag 至 v3 让存量旧库再刷一次。
// SeedPromptIfEmpty 首插入only,旧库已有版本收不到,故用版本管理【追加一个新版本】并切过去,旧版本仍保留在历史里可找回。
// settings flag 守卫 → 只做一次。全新库无需处理。与 reseedGoalsPrompt 完全同构。
func (s *Server) reseedWorkerPrompt() {
	const flag = "worker_prompt_compact_v4"
	if v, _, _ := s.m.pg.GetSetting(flag); v == "true" {
		return
	}
	defer func() { _ = s.m.pg.SetSetting(flag, "true") }() // 无论成功与否只尝试一次
	a, err := s.m.pg.GetAgentByKey("worker")
	if err != nil || a == nil {
		return // 全新库尚未建 agent 行时,seedPrompts 会直接 seed 最新默认,无需此迁移
	}
	tmpl := agent.BuiltinPromptSeeds()["worker"]
	if tmpl == "" {
		return
	}
	// 全新库 seedPrompts 已 seed 最新默认 → 当前版本已等于代码默认,不必再追加重复版本。
	if cur, err := s.m.pg.CurrentPrompt(a.ID); err == nil && cur == tmpl {
		return
	}
	if _, err := s.m.pg.ResetPromptToDefault(a.ID, tmpl); err != nil {
		log.Printf("[prompts] falha ao regravar prompt padrão de worker: %v", err)
		return
	}
	log.Printf("[prompts] nova versão padrão do prompt de worker adicionada (consulta de contexto simplificada, única vez)")
}

// reporterToolCallMessage 必须无条件要求先读一次 get_finding_traffic 再写报告。
// 该工具是只读的、「不依赖捕获开关」,自动绑定关不关都能读到人工绑定的证据。若这里
// 写成「启用自动绑定才读」,默认关闭配置下 reporter 就不会传 evidence_version,
// SetFindingReportVersionByNodeID 便按 legacy 语义写 -1,漏洞详情与 Markdown 导出
// 从此常驻「证据已变更，报告待更新」,而 UI 上没有任何入口能把它清掉。
const reporterToolCallMessage = "Um achado acabou de ser registrado acima via report_finding. Leia no JSON retornado os campos finding_id (ID do registro independente de achado) e finding_node_id (ID do nó de exploração); " +
	"primeiro chame get_finding_traffic(finding_id) para ler a lista atual de evidências e seu version (lista vazia é normal — redija o relatório normalmente); " +
	"se as diretrizes de execução ativarem a vinculação automática, verifique e vincule o tráfego deste achado antes da leitura. Use finding_node_id para detalhes do nó. " +
	"Por fim, salve chamando update_finding_report(finding_id=finding_node_id, report, evidence_version=<versão lida>); " +
	"evidence_version é obrigatório, caso contrário o relatório ficará permanentemente marcado como pendente de atualização. Não misture os dois IDs."

// 旧版触发消息(0.3.8 及更早)。只有仍与它逐字相同的记录才会被迁移覆盖，用户改过的保持原样。
const reporterToolCallMessageV1 = "上面刚有一个漏洞被 report_finding 登记。请从触发上下文里取出 finding_id" +
	"（工具返回 \"finding recorded: <id>\" 里的数字）与任务 id，按你的职责撰写该漏洞的详细报告，" +
	"最后调用 update_finding_report(finding_id, report) 保存。"

// upgradeReporterTriggerMessage 把老库里仍是默认文案的 reporter 触发消息刷成新版本。
// seedReporterAgent 受 reporter_agent_seed_v1 守卫且只在新建 agent 时写触发器，所以
// 升级上来的库拿不到新文案 —— 工具 schema 由 seedFindingTrafficTools 补齐了
// evidence_version，但没有任何东西告诉 reporter 去用它。一次性，且只覆盖未被改动的文案。
func (s *Server) upgradeReporterTriggerMessage() {
	const flag = "reporter_trigger_evidence_version_v1"
	if v, _, _ := s.m.pg.GetSetting(flag); v == "true" {
		return
	}
	defer func() { _ = s.m.pg.SetSetting(flag, "true") }() // 只尝试一次
	triggers, err := s.m.pg.ListTriggersFor("reporter")
	if err != nil {
		log.Printf("[reporter] falha ao ler gatilhos: %v", err)
		return
	}
	for _, t := range triggers {
		if !t.OnToolCall || t.ToolCallMessage != reporterToolCallMessageV1 {
			continue // 用户改过或不是 finding 触发器，不动。
		}
		t.ToolCallMessage = reporterToolCallMessage
		if err := s.m.pg.UpdateTrigger(t); err != nil {
			log.Printf("[reporter] falha ao atualizar mensagem de gatilho: %v", err)
			return
		}
		log.Printf("[reporter] mensagem de gatilho atualizada para ler e retornar evidence_version")
	}
}

// seedReporterAgent 预置一个「报告撰写」自定义 agent(builtin=false，可在 UI 编辑/删除)：
// 绑定 update_finding_report + 任务查询工具，并挂一个「report_finding 被调用即触发」的
// 触发器 —— 每登记一个漏洞就唤起它写详细报告。一次性(settings flag 守卫)：用户删掉后不再重建。
// 依赖：orchestration 工具已在本函数上方 SeedTool 入库，故绑定得上。
func (s *Server) seedReporterAgent() {
	const flag = "reporter_agent_seed_v1"
	if v, _, _ := s.m.pg.GetSetting(flag); v == "true" {
		return
	}
	defer func() { _ = s.m.pg.SetSetting(flag, "true") }() // 无论成功与否只尝试一次

	if exist, _ := s.m.pg.GetAgentByKey("reporter"); exist != nil {
		return // key 已被占用(用户手建过)——不覆盖
	}
	a, err := s.m.pg.CreateAgent("reporter", "Elaboração de Relatório de Vulnerabilidade",
		"Elaboração detalhada de relatório de vulnerabilidade: acionada automaticamente ao encontrar uma vulnerabilidade, coleta evidências e processo de execução, escreve o relatório Markdown e faz write-back.")
	if err != nil {
		log.Printf("[reporter] falha ao criar agente: %v", err)
		return
	}
	if err := s.m.pg.SeedPromptIfEmpty(a.ID, agent.ReporterDefaultPrompt); err != nil {
		log.Printf("[reporter] falha no seed do prompt: %v", err)
	}
	// 触发运行策略：parallel + none —— 一漏洞一报告、多个 finding 并发各写各的。
	// merge 必须为 none：否则(默认 all)一波 finding 会被合并成一次运行，并行就没意义。
	// maxParallel=5：同时最多 5 个报告会话，避免瞬时太多 LLM 调用。
	if err := s.m.pg.SetAgentTriggerBehavior("reporter", "parallel", "none", 5); err != nil {
		log.Printf("[reporter] falha ao configurar política de execução de gatilho: %v", err)
	}
	// 绑定它需要的工具：写报告 + 读证据/执行过程/态势。
	if err := s.m.pg.AddAgentToToolBinding("reporter", []string{
		"update_finding_report", "get_task_node_detail", "list_task_findings",
		"get_task_worker_trace", "list_task_worker_traces", "search_task_worker_traces",
		"get_task_graph",
	}); err != nil {
		log.Printf("[reporter] falha ao vincular ferramentas: %v", err)
	}
	// 触发器：report_finding 被调用即触发（工具返回 "finding recorded: <id>" 带上 finding_id，
	// 任务 id 也在触发消息里）。
	if _, err := s.m.pg.CreateTrigger(&db.AgentTrigger{
		AgentKey:        "reporter",
		Enabled:         true,
		OnToolCall:      true,
		ToolNames:       []string{"report_finding"},
		ToolCallMessage: reporterToolCallMessage,
	}); err != nil {
		log.Printf("[reporter] falha ao criar gatilho: %v", err)
	}
	log.Printf("[reporter] agente de elaboração de relatórios e gatilho de finding pré-configurados")
}

// seedAutoReportFindingBinding adds "auto" to report_finding's binding ONCE so
// conversation-context agents can call it without requiring an intent_id.
func (s *Server) seedAutoReportFindingBinding() {
	const flag = "auto_report_finding_v1"
	if v, _, _ := s.m.pg.GetSetting(flag); v == "true" {
		return
	}
	if err := s.m.pg.AddAgentToToolBinding("auto", []string{"report_finding"}); err != nil {
		log.Printf("[auto] falha na vinculação padrão de report_finding: %v", err)
		return
	}
	_ = s.m.pg.SetSetting(flag, "true")
}

// seedPlannerDefaultBindings adds "planner" to report_finding's binding ONCE
// (guarded by a settings flag), so existing DBs — whose report_finding row was
// seeded as worker-only — also let the planner record findings. Fresh DBs already
// get it via PlannerTools(); this only backfills without overriding a user unbind.
func (s *Server) seedPlannerDefaultBindings() {
	const flag = "planner_report_finding_v1"
	if v, _, _ := s.m.pg.GetSetting(flag); v == "true" {
		return
	}
	if err := s.m.pg.AddAgentToToolBinding("planner", []string{"report_finding"}); err != nil {
		log.Printf("[planner] falha na vinculação padrão de report_finding: %v", err)
		return
	}
	_ = s.m.pg.SetSetting(flag, "true")
}

// seedPlannerListAssetsBinding adds "planner" to list_assets's binding ONCE
// (guarded by a settings flag), so existing DBs — whose list_assets row was seeded
// as auto/pentest-only — also let the planner query the asset store by DSL. Fresh
// DBs already get it via PlannerTools(); this only backfills without overriding a
// user unbind.
func (s *Server) seedPlannerListAssetsBinding() {
	const flag = "planner_list_assets_v1"
	if v, _, _ := s.m.pg.GetSetting(flag); v == "true" {
		return
	}
	if err := s.m.pg.AddAgentToToolBinding("planner", []string{"list_assets"}); err != nil {
		log.Printf("[planner] falha na vinculação padrão de list_assets: %v", err)
		return
	}
	_ = s.m.pg.SetSetting(flag, "true")
}

// seedCompanyScopeRebind changes add_company_scope's default binding ONCE on
// existing DBs (guarded by a settings flag): the tool moves off worker and onto
// planner — defining a company's asset scope is a planning/main/auto concern, not
// something a worker does mid-exploration. Fresh DBs already get planner via
// PlannerTools() and lack worker via WorkerTools(); this only backfills old rows.
// One-shot + flag-guarded so a user who later re-binds worker isn't overridden.
func (s *Server) seedCompanyScopeRebind() {
	const flag = "company_scope_rebind_v1" // worker→planner 默认绑定切换
	if v, _, _ := s.m.pg.GetSetting(flag); v == "true" {
		return
	}
	if err := s.m.pg.AddAgentToToolBinding("planner", []string{"add_company_scope"}); err != nil {
		log.Printf("[planner] falha na vinculação padrão de add_company_scope: %v", err)
		return
	}
	if err := s.m.pg.RemoveAgentFromTool("worker", "add_company_scope"); err != nil {
		log.Printf("[worker] falha ao desvincular add_company_scope: %v", err)
		return
	}
	_ = s.m.pg.SetSetting(flag, "true")
}

// seedWorkerReadToolsUnbind strips the read-context tools off worker's default
// binding ONCE on existing DBs (guarded by a settings flag): a worker executes one
// intent and writes back — reading facts/companies and listing all workers' traces is
// a planning/main concern, not the executor's. Fresh DBs already lack these via
// WorkerTools(); this only backfills old rows without overriding a user who
// deliberately re-binds worker. Each RemoveAgentFromTool is per-tool +
// membership-guarded, so planner/mainagent bindings of the same tool are untouched.
//
// NOTE: search_all_worker_traces / get_worker_trace / node_detail are intentionally NOT
// unbound — worker owns them for cross-work look-back + node drill-down (see WorkerTools).
// They used to be in this list back when worker lacked them; seedWorkerReadbackRebind
// repairs DBs whose old run stripped them.
func (s *Server) seedWorkerReadToolsUnbind() {
	const flag = "worker_readtools_unbind_v1"
	if v, _, _ := s.m.pg.GetSetting(flag); v == "true" {
		return
	}
	for _, k := range []string{
		"list_facts", "list_companies", "list_worker_traces",
	} {
		if err := s.m.pg.RemoveAgentFromTool("worker", k); err != nil {
			log.Printf("[worker] falha ao desvincular %s de worker: %v", k, err)
			return // 出错则不落 flag，下次启动重试
		}
	}
	_ = s.m.pg.SetSetting(flag, "true")
}

// seedWorkerReadbackRebind re-binds the cross-work look-back / drill-down tools onto
// worker ONCE (guarded by a settings flag): an earlier seedWorkerReadToolsUnbind wrongly
// stripped search_all_worker_traces / get_worker_trace / node_detail from worker after
// they had been added to WorkerTools(), so any DB that ran that migration lost them.
// Fresh DBs already have them via WorkerTools() and this is a harmless no-op there.
// One-shot + flag-guarded so a user who later deliberately unbinds them isn't overridden.
func (s *Server) seedWorkerReadbackRebind() {
	const flag = "worker_readback_rebind_v2" // v2: 追加 node_detail
	if v, _, _ := s.m.pg.GetSetting(flag); v == "true" {
		return
	}
	if err := s.m.pg.AddAgentToToolBinding("worker", []string{
		"search_all_worker_traces", "get_worker_trace", "node_detail",
	}); err != nil {
		log.Printf("[worker] falha ao revincular ferramentas de consulta/detalhe ao worker: %v", err)
		return // 出错则不落 flag，下次启动重试
	}
	_ = s.m.pg.SetSetting(flag, "true")
}

// seedAutoDefaultBindings adds "auto" to the task-op + platform tools' bindings
// ONCE (guarded by a settings flag), so existing DBs whose tool rows were seeded
// before Auto existed still give Auto its default toolset — without re-adding it
// after a user deliberately unbinds.
func (s *Server) seedAutoDefaultBindings() {
	const flag = "auto_default_bindings_v4" // v4: 加入 read_task_file 只读跨容器产物查看工具
	if v, _, _ := s.m.pg.GetSetting(flag); v == "true" {
		return
	}
	keys := make([]string, 0, len(platformToolKeys)+13)
	for _, t := range s.orchestrationTools() {
		keys = append(keys, t.Name())
	}
	keys = append(keys, platformToolKeys...)
	// 资产工具：Auto 操作平台常要看/登记资产、管理公司范围。
	keys = append(keys, "insert_assets", "add_company_scope", "list_assets")
	if err := s.m.pg.AddAgentToToolBinding("auto", keys); err != nil {
		log.Printf("[auto] falha na vinculação padrão: %v", err)
		return
	}
	_ = s.m.pg.SetSetting(flag, "true")
}

// seedTaskReopenBindings adds the task reopen/steering orchestration tools to
// existing DBs ONCE (guarded by a settings flag), without re-adding unrelated
// tools a user may have deliberately unbound.
func (s *Server) seedTaskReopenBindings() {
	const flag = "task_reopen_bindings_v1"
	if v, _, _ := s.m.pg.GetSetting(flag); v == "true" {
		return
	}
	if err := s.m.pg.AddAgentToToolBinding("auto", []string{"resume_task", "set_task_goals", "add_task_intent"}); err != nil {
		log.Printf("[auto] falha na vinculação padrão das ferramentas de reabertura/direcionamento de tarefa: %v", err)
		return
	}
	if err := s.m.pg.AddAgentToToolBinding("mainagent", []string{"resume_task"}); err != nil {
		log.Printf("[mainagent] falha na vinculação padrão de resume_task: %v", err)
		return
	}
	_ = s.m.pg.SetSetting(flag, "true")
}
