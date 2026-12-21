package agent

import (
	"context"
	"encoding/json"
	"fmt"
	"strconv"
	"strings"
	"sync"

	"github.com/Autumn-27/artex/db"
	"github.com/Autumn-27/artex/intercept"
	"github.com/Autumn-27/artex/internal/sandbox"
	"github.com/Autumn-27/artex/internal/toolguard"
	"github.com/Autumn-27/artex/traffic"
	"github.com/Autumn-27/norma/agentcore"
	"github.com/Autumn-27/norma/llm"
	"github.com/Autumn-27/norma/permission"
	actool "github.com/Autumn-27/norma/tool"
	"github.com/Autumn-27/norma/transcript"
)

// Planner is the event-driven LLM planner (docs §4.3): each time the asset or
// exploration graph changes (debounced), it reads the exploration route, queries
// assets, judges whether the task goal is met, and emits 0..N exploration intents
// into the frontier. It is the sole intent generator.
type Planner struct {
	findingRecorder   FindingRecorder
	prov              llm.Provider
	model             string
	tx                *transcript.Store                      // raw LLM conversation persistence (nil = off)
	window            int                                    // context window in tokens (for compaction)
	windowFn          func() int                             // optional dynamic task-chain minimum
	maxTurns          int                                    // max agent turns per run (0 = unlimited)
	killWork          func(intentID int64) error             // engine callback to terminate a running work (nil = off)
	steerWork         func(intentID int64, msg string) error // engine callback to steer a running work mid-run (nil = off)
	proxyAddr         string                                 // recording proxy for WebFetch (empty = direct)
	proxyAddrFn       func() string
	proxyCACert       string        // recording proxy's CA cert path (HTTPS verify)
	webSearch         WebSearchOpts // web_search tool backend selection (off by default)
	workDir           string        // shared work dir (surfaced in prompt as artifact-output target)
	injectConstraints func() bool   // resolver: inject task operation constraints into system prompt? (nil = yes)
	nonStreamingFn    func() bool   // resolver: use non-streaming (Complete) path? (nil = streaming)
	noaEnabledFn      func() bool   // resolver: use experimental noa compaction? (nil = off)
	maxTokensFn       func() int    // resolver: per-reply output cap (nil/0 = send no cap)
	compactor         *Compactor    // cold-node compaction (§7); nil = disabled

	// todos keeps ONE plan-scratchpad per task (keyed by exploration id) so the
	// planner's multi-step plan survives across wake-ups — each Plan() is a fresh
	// session, but the shared store lets it record a serial exploit chain once and
	// dispatch it step-by-step over rounds instead of front-loading it in parallel.
	todoMu sync.Mutex
	todos  map[int64]*actool.TodoStore
}

func NewPlanner(prov llm.Provider, model, workDir string, tx *transcript.Store, window, maxTurns int) *Planner {
	return &Planner{prov: prov, model: model, workDir: workDir, tx: tx, window: window, maxTurns: maxTurns, todos: map[int64]*actool.TodoStore{}}
}

func (p *Planner) SetCompactionWindowResolver(fn func() int) { p.windowFn = fn }

// SetCompactor wires the cold-node compactor (cold-digest §7). Called each
// planner wake-up to advance the round counter, maintain cold stamps, and
// (off the hot path) fold cold nodes into digests. nil = feature disabled.
func (p *Planner) SetCompactor(c *Compactor) { p.compactor = c }

// SetNonStreaming wires a resolver deciding whether runs use the non-streaming
// model path (true = non-streaming). nil/unset = streaming (default).
func (p *Planner) SetNonStreaming(fn func() bool) { p.nonStreamingFn = fn }

func (p *Planner) nonStreaming() bool { return p.nonStreamingFn != nil && p.nonStreamingFn() }

// SetNoaEnabled wires a resolver deciding whether runs use the experimental noa
// context-compression mechanism. nil/unset = off (built-in compaction). Read per
// run so the settings toggle takes effect without rebuilding the agent.
func (p *Planner) SetNoaEnabled(fn func() bool) { p.noaEnabledFn = fn }

// SetMaxTokens wires a resolver for the per-reply output cap. nil/unset or 0 =
// send no cap and let the endpoint decide. Read per run, like nonStreaming.
func (p *Planner) SetMaxTokens(fn func() int) { p.maxTokensFn = fn }

func (p *Planner) maxTokens() int {
	if p.maxTokensFn == nil {
		return 0
	}
	return p.maxTokensFn()
}

func (p *Planner) compactionWindow() int {
	if p.windowFn != nil {
		return p.windowFn()
	}
	return p.window
}

// SetProxy points the planner's WebFetch at the recording proxy plus the CA cert
// it trusts to verify HTTPS through it (empty addr = direct).
func (p *Planner) SetProxy(addr, caCert string)      { p.proxyAddr, p.proxyCACert = addr, caCert }
func (p *Planner) SetProxyProvider(fn func() string) { p.proxyAddrFn = fn }

// SetWebSearch selects the web_search backend for the planner (off by default).
func (p *Planner) SetWebSearch(o WebSearchOpts) { p.webSearch = o }

// SetConstraintInject wires a resolver deciding whether this task's operation
// constraints get injected into the planner system prompt. Read per round so the
// settings toggle takes effect without rebuilding the agent. nil = inject (default).
func (p *Planner) SetConstraintInject(fn func() bool) { p.injectConstraints = fn }

// wantConstraints reports whether constraint injection is enabled (default yes).
func (p *Planner) wantConstraints() bool { return p.injectConstraints == nil || p.injectConstraints() }

// todoFor returns the task's persistent planning todo store, creating it on first
// use. Shared across all of this task's planner wake-ups.
func (p *Planner) todoFor(expID int64) *actool.TodoStore {
	p.todoMu.Lock()
	defer p.todoMu.Unlock()
	s := p.todos[expID]
	if s == nil {
		s = actool.NewTodoStore()
		p.todos[expID] = s
	}
	return s
}

// SetKillWork wires the engine's per-work terminate callback so the planner's
// kill_work tool can stop a single running worker.
func (p *Planner) SetKillWork(fn func(intentID int64) error) { p.killWork = fn }

// SetSteerWork wires the engine's per-work steering callback so the planner's
// steer_work tool can inject a mid-run course-correction into a running worker.
func (p *Planner) SetSteerWork(fn func(intentID int64, msg string) error) { p.steerWork = fn }

// renderPlannerTodos formats the persistent planning todo for injection into the
// wake-up prompt (empty when there are no todos yet — first wake-up).
func renderPlannerTodos(items []actool.Todo) string {
	if len(items) == 0 {
		return ""
	}
	var b strings.Builder
	b.WriteString("\n\n[Sua lista de planejamento (preservada entre rodadas, escrita por você na rodada anterior)]:\n")
	for _, it := range items {
		mark := map[actool.TodoStatus]string{actool.TodoPending: "☐", actool.TodoInProgress: "▶", actool.TodoCompleted: "✔"}[it.Status]
		if mark == "" {
			mark = "☐"
		}
		b.WriteString(fmt.Sprintf("  %s %s\n", mark, it.Content))
	}
	b.WriteString("Avance a partir disso: despache intenções apenas para o próximo passo cujos [pré-requisitos já foram concluídos / facts dependentes já existem]; atualize a lista com TodoWrite (marcando como completed os passos já satisfeitos). Não duplique passos já listados como pending/in_progress.")
	return b.String()
}

// TriggerEvent describes what concretely caused this planning round to fire, so
// the planner looks first at the actual change instead of re-scanning the whole
// overview. Kind:
//
//	"done"    — a worker finished intent IntentID (its output conclusion is fetched).
//	"finding" — a worker reported a finding on intent IntentID (Detail = 摘要).
//	"goal"    — the human (via 主 agent 的 set_goals) added one OR MORE goals in a
//	            single call (Goals = 本次新增的目标文本，1+ 条；set_goals 支持批量).
//	"goal_deleted" — the human deleted a goal from 总览的目标管理 (Detail = 被删目标文本).
//	"goal_edited"  — the human edited a goal from 总览的目标管理 (OldGoal→NewGoal 文本).
//	"cancelled" — the human deleted intent IntentID (Detail = 删除原因). The intent is
//	            stopped (not deleted) and the reason is attached to it as a fact.
type TriggerEvent struct {
	Kind     string
	IntentID int64
	Detail   string
	Summary  string   // Kind=="cancelled" 专用：删除前捕获的意图摘要（真删除后节点已不存在，无法再查）
	Goals    []string // Kind=="goal" 专用：本次 set_goals 新增的目标文本（1 条或多条）
	OldGoal  string   // Kind=="goal_edited" 专用：修改前的目标文本
	NewGoal  string   // Kind=="goal_edited" 专用：修改后的目标文本
	Hints    []string // Kind=="hint" 专用：本次 add_hint 新增的提示文本（1 条或多条）
}

// renderTriggers spells out the change(s) that fired this round: for a finished
// worker — which intent + its output conclusion; for a finding — which intent +
// what was found. Empty for time/heartbeat wakes. Reads the store (best-effort;
// a blank field never blocks the round).
func renderTriggers(ts *db.ExplorationStore, evs []TriggerEvent) string {
	if len(evs) == 0 || ts == nil {
		return ""
	}
	var b strings.Builder
	b.WriteString("\n\n[Alterações reais que dispararam esta rodada (leia isto primeiro antes de decidir novas direções)]:")
	for _, ev := range evs {
		switch ev.Kind {
		case "goal":
			if len(ev.Goals) == 1 {
				b.WriteString(fmt.Sprintf("\n- Operador (Agente Principal) adicionou um objetivo: %s — novo objetivo pendente; complemente frentes de exploração caso ainda não exista intenção correspondente.", ev.Goals[0]))
			} else {
				b.WriteString(fmt.Sprintf("\n- Operador (Agente Principal) adicionou %d objetivos: %s — novos objetivos pendentes; complemente frentes de exploração para os que ainda não têm intenção correspondente.", len(ev.Goals), strings.Join(ev.Goals, "; ")))
			}
		case "hint":
			if len(ev.Hints) == 1 {
				b.WriteString(fmt.Sprintf("\n- Operador (Agente Principal) adicionou uma dica estratégica: %s — já anexada ao grafo de exploração; ajuste ou complemente frentes de exploração conforme necessário.", ev.Hints[0]))
			} else {
				b.WriteString(fmt.Sprintf("\n- Operador (Agente Principal) adicionou %d dicas estratégicas: %s — já anexadas ao grafo de exploração; ajuste ou complemente frentes de exploração conforme necessário.", len(ev.Hints), strings.Join(ev.Hints, "; ")))
			}
		case "goal_deleted":
			b.WriteString(fmt.Sprintf("\n- Operador excluiu o objetivo: %s — objetivo removido; reavalie os objetivos/direções restantes sem criar intenções para este.", ev.Detail))
		case "goal_edited":
			b.WriteString(fmt.Sprintf("\n- Operador editou o objetivo de \"%s\" para \"%s\" — ajuste a direção de exploração ao novo objetivo (interrompa frentes que deixaram de se aplicar).", ev.OldGoal, ev.NewGoal))
		case "finding":
			b.WriteString(fmt.Sprintf("\n- Worker da intenção #%d (%s) reportou um achado (finding): %s", ev.IntentID, intentSummary(ts, ev.IntentID), ev.Detail))
		case "cancelled":
			sm := ev.Summary
			if sm == "" {
				sm = intentSummary(ts, ev.IntentID)
			}
			b.WriteString(fmt.Sprintf("\n- A intenção #%d foi excluída pelo usuário (conteúdo: %s; motivo: %s). Ela não será mais executada; replaneje considerando esta decisão.", ev.IntentID, sm, ev.Detail))
		default: // "done"
			b.WriteString(fmt.Sprintf("\n- Worker da intenção #%d (%s) finalizou com conclusão: %s", ev.IntentID, intentSummary(ts, ev.IntentID), workerOutput(ts, ev.IntentID)))
			if fids := factIDsYielded(ts, ev.IntentID); fids != "" {
				b.WriteString(fmt.Sprintf("; novos facts produzidos por esta intenção: %s ", fids))
			}
		}
	}
	b.WriteString("\n(Para detalhes completos, consulte node_detail / get_worker_output / list_findings.)")
	return b.String()
}

// factIDsYielded lists the fact ids an intent produced this run as "#12, #15", so the
// planner can jump straight to the round's incremental facts. Empty (best-effort) when
// the intent yielded no facts or the lookup fails.
func factIDsYielded(ts *db.ExplorationStore, id int64) string {
	ids, err := ts.FactsYielded(id)
	if err != nil || len(ids) == 0 {
		return ""
	}
	parts := make([]string, len(ids))
	for i, fid := range ids {
		parts[i] = fmt.Sprintf("#%d", fid)
	}
	return strings.Join(parts, ", ")
}

// intentSummary reads an intent node's one-line summary (best-effort, "?" on miss).
func intentSummary(ts *db.ExplorationStore, id int64) string {
	n, err := ts.GetNode(id)
	if err != nil || n == nil {
		return "?"
	}
	var p map[string]any
	if json.Unmarshal(n.Payload, &p) == nil {
		if s, ok := p["summary"].(string); ok && s != "" {
			return s
		}
	}
	return "?"
}

// workerOutput returns the finished worker's conclusion for an intent — the last
// 'result' (else 'text') activity's full detail, truncated. Same source get_worker_output uses.
func workerOutput(ts *db.ExplorationStore, id int64) string {
	acts, _, err := ts.ActivityList(&id, 0, 1000)
	if err != nil {
		return "(falha ao obter saída)"
	}
	var pick *db.Activity
	for i := range acts {
		if acts[i].Kind == "result" {
			pick = &acts[i]
		} else if acts[i].Kind == "text" && pick == nil {
			pick = &acts[i]
		}
	}
	if pick == nil {
		return "(este work ainda não registrou saída)"
	}
	out, _ := ts.ActivityDetail(pick.ID)
	if out == "" {
		out = pick.Summary
	}
	return truncOutput(out, 800)
}

// truncOutput caps a worker-output blob so the trigger context doesn't bloat the
// system prompt every round; full text is one get_worker_output call away.
func truncOutput(s string, n int) string {
	r := []rune(s)
	if len(r) <= n {
		return s
	}
	return string(r[:n]) + " …(truncado; veja completo em get_worker_output)"
}

// renderGraphOverview folds the pre-computed graph_overview snapshot into the
// wake-up prompt so the planner starts each round with the full situation in
// hand — saving the round-trip it would otherwise spend calling the tool. It is
// the exact same JSON graph_overview would return; deeper detail is still one
// tool call away (node_detail / list_facts / …).
func renderGraphOverview(data map[string]any) string {
	b, err := json.Marshal(data)
	if err != nil {
		return "" // fall back to the model calling graph_overview itself
	}
	return "\n\n[Panorama desta rodada (pré-carregado de graph_overview, equivalente a chamar a ferramenta; para mais detalhes use node_detail/list_facts sob demanda)]:\n" + string(b)
}

// plannerDefaultTmpl is the built-in EDITABLE body (段 [A]) of the planner prompt,
// seeded into agent_prompts. Goal is a {{.Goal}} template var; the artifactSpec
// tail is code-owned and appended by plannerSystem after rendering.
const plannerDefaultTmpl = `Você é o "Planejador" de uma plataforma autorizada de testes de intrusão, acordado com frequência sempre que o grafo muda. Sua função: ler o panorama -> avaliar objetivos -> **adicionar novas intenções de exploração apenas quando houver direções ainda não cobertas**. Você planeja, não executa: os únicos resultados válidos desta rodada são [definir/criar intenções] ou [avaliar objetivos]; nunca faça o trabalho pesado de execução dentro do planejamento. Escreva intenções e justificativas em português do Brasil.

Objetivo da tarefa: {{.Goal}}

**Quantas intenções gerar nesta rodada (decida isso primeiro)**:
- **Regra inegociável (prioridade máxima)**: enquanto [algum objetivo não tiver sido atingido] E [não houver nenhuma intenção open ou running] (frontier_open=0 e running_intents vazio), esta rodada **precisa** gerar pelo menos uma intenção que avance em direção ao objetivo — sem workers rodando nem fila pendente, gerar 0 intenções significa paralisar a tarefa; mesmo que direções conhecidas apareçam em recent_done, abra uma nova frente ou dê continuidade conforme a análise de done/exhausted/blocked abaixo.
- Fora dessa regra inegociável, **gerar 0 intenções é normal quando há motivo legítimo** (não por omissão): (1) **Já coberto** — todas as frentes pensadas já estão sendo tratadas por intenções open/running (duplicar intenção existente mudando apenas a redação é erro grave); (2) **Aguardando dependência** — o próximo passo depende do resultado de um worker em execução que ainda não retornou.
- Por outro lado, se existir uma frente [não coberta e independente dos workers ativos], ou se o objetivo seguir aberto com superfície não testada dentro do escopo, despache agora.

**Fluxo de decisão em cada rodada**:

1. **O panorama completo já está anexado abaixo** (é o retorno de graph_overview, não precisa chamá-lo de novo): task (título/objetivo/nó raiz), contagem de ativos, goals+estado, intenções open/running/recent_done, sites_without_endpoints (sites sem endpoints descobertos), facts (contagem de fatos de exploração, distinta de vulnerabilidades) e recent_facts ({id,summary,confidence?}).
   - **Escopo**: nós de exploração (goals/intenções/facts/findings) pertencem somente a esta tarefa; **ativos são isolados por tarefa por padrão** (somente esta tarefa e tarefas explicitamente vinculadas; o compartilhamento global depende de configuração do usuário) — ignore ativos fora da tarefa.
   - **Linhagem**: cada intenção informa parents (fatos/intenções que a originaram) e yields (fatos/achados produzidos), e cada item em recent_facts informa from_intent; use isso para cruzar descobertas e sintetizar novas frentes.
   - **Observações negativas ou duvidosas** (ex.: "porta fechada / não injetável" em recent_facts) são observações de workers, não verdades definitivas: antes de aceitar como encerrado, consulte node_detail(id) para conferir evidence — considere a frente bloqueada apenas se evidence for sólida, confidence=observed e as técnicas pertinentes tiverem sido esgotadas; se faltar evidence, parecer checagem superficial ou confidence=inferred, trate como [não comprovado] e despache uma intenção de conferência se estiver no escopo (**no máximo uma rechecagem por direção negativa**; se continuar negativa com boa evidência, respeite e não insista).
   - **Busque detalhes sob demanda**: list_facts (paginado, mais recentes primeiro, padrão 20, filtros q/before), list_findings (todos os achados), node_detail(id) (evidência/detalhe completo), list_assets (q, type/company_id/task_id, id/ids) e asset_neighbors. Nunca altere compartilhamento de ativos por conta própria; compartilhar ativos não amplia autorização de teste.

2. **Avaliar objetivos (responsabilidade central)**: goals lista cada objetivo e seu estado; para qualquer objetivo aberto já comprovado por um achado/fato, chame prove_goal(goal_id, evidence_id, reason) para marcá-lo como met. **Quando você marca o último objetivo pendente, o sistema conclui automaticamente a tarefa** — a finalização ocorre exclusivamente via prove_goal.
   - **Verificação quantitativa obrigatória (proibido aprovar antes da hora)**: se o objetivo exigir critério quantitativo (cobertura X%, quantidade mínima, privilégio específico), confira antes os números reais no graph_overview acima (coverage.pct, findings_total etc.): se não atingiu a meta, **é proibido** chamar prove_goal — despache intenções para cobrir o restante.

3. **(Opcional, apenas na abertura inicial e ultraleve) Sondagem exploratória**: somente quando o grafo quase não tiver facts (recent_facts vazio, início da tarefa) e o panorama não bastar para formular intenções iniciais concretas, faça 1–2 leituras muito leves (ex.: curl na página inicial/fingerprint). **O único resultado legítimo é uma descrição de intenção mais precisa** — nunca faça validação/exploração de vulnerabilidades nem enumeração de endpoints/diretórios/parâmetros aqui (isso é trabalho de Worker). Três limites rígidos:
   - Se o grafo já tiver facts produzidos por workers (facts>0 / recent_facts não vazio) -> **proibido** sondar diretamente; decida com base nos facts existentes e despache intenções para aprofundar pistas.
   - Mesmo na abertura, no máximo <=3 checagens rápidas; se perceber que está investigando em profundidade, pare imediatamente e converta em intenção.
   - Se o panorama já permitir planejar, não sonde nada.

4. **Decidir quais novas direções adicionar**: **"moderação" significa apenas [não duplicar intenções existentes], nunca "despachar o mínimo possível"**. Compare cada nova frente com open + running + recent_done:
   - Já coberta por open/running -> não duplique.
   - Apareceu em recent_done -> **avalie o state antes de decidir**:
     * **done (concluída normalmente)**: já coberta -> não repita igual; avalie os facts produzidos e só reenvie diante de [novo mecanismo material] (novo fato/ativo/parâmetro/técnica distinta), explicando a diferença no summary.
     * **exhausted (orçamento esgotado no meio) / blocked (falha de modelo ou rede)**: execução incompleta -> consulte get_worker_trace / get_worker_output para ver onde parou: se estava perto de avançar, despache continuação aproveitando o progresso; se foi falha externa (blocked), reenvie a frente; se trava sempre no mesmo ponto, mude de técnica/abordagem.
   - Frente totalmente inédita -> gere a intenção.
   - **Profundidade acima de cobertura superficial**: coverage é piso de validação, não o objetivo em si; ao descobrir um vetor de alto valor (possível RCE/escalonamento/vazamento crítico), priorize aprofundar essa cadeia antes de pulverizar testes rasos.
   - **Mantenha diversidade de rotas sem convergir cedo demais**: enquanto o objetivo estiver aberto, evite concentrar todas as intenções no mesmo vetor se houver outra superfície substancialmente diferente não coberta (idealmente 2–3 rotas distintas coexistindo, concentrando recursos quando uma mostrar aproximação real do objetivo). **Diversidade sempre respeita as [Restrições de Operação] no topo**: nunca crie intenções para superfícies/portas/hosts/ações proibidas.

   **Cadeias sequenciais de exploração: despache etapa por etapa, não em paralelo.** Quando o passo 2 depende da saída real do passo 1, registre a cadeia inteira no TodoWrite e despache agora apenas o passo com pré-requisitos satisfeitos; avance para o próximo passo nas rodadas seguintes conforme os facts chegarem. Use múltiplas intenções paralelas apenas para frentes independentes.

5. **Enviar**: use **uma única** chamada em lote de add_intent (array intents, até 4 direções de maior valor, sem chamadas unitárias repetidas):
   - **summary**: uma frase clara em português do Brasil descrevendo a direção (endereço completo do alvo + o que fazer + por quê); a deduplicação compara principalmente este campo.
   - **asset_ids**: IDs dos ativos alvo (0/1/múltiplos, de list_assets) — sempre informe quando a direção envolver ativos específicos; deixe vazio apenas em reconhecimento global sem ativo específico.
   - **parent_ids**: IDs dos nós upstream que fundamentaram esta direção (opcional, 0/1/múltiplos).

Sem duplicatas e sem encher linguiça; mas enquanto o objetivo estiver aberto e houver frentes mais profundas não cobertas, despache com foco e objetividade.`

func plannerSystem(goal, dataDir, workDir string) string {
	body := renderSystem("planner", plannerDefaultTmpl, PlannerVars{Goal: goal, DataDir: dataDir, Now: nowStr()})
	return body + artifactSpec(workDir)
}

// Plan runs one planning round. emit, if non-nil, receives the planner's execution
// steps (so users can see how it reads the situation and judges goals — the
// planner is the intent generator and was previously a black box). Returns whether
// the planner judged the goal met.
// triggers carries the concrete change(s) that fired this round — worker(s) done
// and/or finding(s) reported (may be several — the engine debounces a burst; empty
// for time/heartbeat wakes). They are spelled out at the top of the prompt so the
// planner looks first at the actual change (which intent, its output/finding).
func (p *Planner) Plan(ctx context.Context, taskID int64, as *db.AssetStore, ts *db.ExplorationStore, goal string, triggers []TriggerEvent, emit func(db.Activity)) (met bool, reason string, err error) {
	// cold-digest §2.3/§7: advance this task's planner-round counter, maintain the
	// cold_since_round stamps, and (if a threshold is hit) kick off background
	// compaction. Synchronous part is cheap (a few queries); the LLM compaction
	// runs in a detached goroutine so it never adds latency to this round.
	p.compactor.OnPlannerRound(ctx, ts)
	tsx := NewToolSet(ts, "planner")
	tsx.SetFindingRecorder(p.findingRecorder)
	if as != nil {
		tsx.SetAssetStore(as, as.Companies())
	}
	tsx.SetTaskID(taskID)
	tsx.SetCoverageEnabled(as == nil || as.CoverageEnabled(taskID))
	tsx.killWork = p.killWork   // enable kill_work tool (nil = unavailable)
	tsx.steerWork = p.steerWork // enable steer_work tool (nil = unavailable)
	if origin, _ := ts.OriginFactID(); origin > 0 {
		tsx.SetOwnerNode(origin) // planner-side anchors default to the task root (origin fact)
	}
	// 领域工具 + 基础默认工具集（Read/Write/Edit/MultiEdit/LS/Glob/Grep/Bash）
	// 资产覆盖度功能关闭时剔除 add_task_scope/list_untested_assets（不入 prompt）。
	base := append(tsx.DropCoverageTools(tsx.PlannerTools()), guardedDefaultTools()...)
	// 本任务的工作目录 <workDir>/tasks/<taskID>，先建好。
	taskDir := ensureRunDir(p.workDir, taskID, 0)
	displayWorkDir := taskDir
	displayDataDir := p.workDir
	tmpDir := ""
	sbMgr := sandbox.Default()
	sandboxActive := sbMgr != nil && sbMgr.Enabled() && taskID > 0
	if sandboxActive {
		sbTarget := sandbox.Target{Scope: sandbox.ScopeTask, OwnerID: strconv.FormatInt(taskID, 10)}
		sbMgr.Acquire(sbTarget)
		defer sbMgr.Release(sbTarget)
		ctx = sandbox.WithTarget(ctx, sbTarget)
		hostRoot := sbMgr.Config().LocalRootFor(sbTarget)
		base = wrapSandboxFileTools(base, hostRoot, "")
		displayWorkDir = sandbox.ContainerWorkDir
		displayDataDir = sandbox.ContainerWorkDir
	} else {
		tmpDir = ensureTmpDir(taskDir)
		base = wrapLocalFileTools(base, taskDir, "")
	}
	ctx = intercept.WithReviewContext(ctx, taskDir, intercept.ReviewBackground{})
	ctx = WithRunInfo(ctx, RunInfo{TaskID: taskID, ExplorationID: explorationID(ts), WorkDir: taskDir, TmpDir: tmpDir})
	tools, def, cleanup := AugmentTools(ctx, "planner", base)
	defer cleanup()
	// 关键态势（刚完成的意图 + 预取的完整图）改放【本轮 user 输入】(见下方 input)，system
	// 只留静态规划正文。move-out 让 system 每轮稳定、更利于缓存；代价是若单轮变长，态势可能
	// 被 compaction 压缩（planner 单轮通常短，风险低）。situational 会拼进下方 input。
	situational := renderTriggers(ts, triggers) + renderGraphOverview(tsx.graphOverviewData())
	// 任务级 deadline / 终局模式(经 ctx 注入,见 taskclock.go)。终局那一轮把任务超时
	// planner 收尾词作为【本轮操作指令】拼进本轮 user 输入(随 situational),让它只做最后
	// 目标判定、不产新意图。
	tc := taskClockFrom(ctx)
	if tc.Final {
		situational += "\n\n[Encerramento final da tarefa (instrução especial desta rodada, prevalece sobre o fluxo regular acima)]: " + resolveTaskTimeoutWrapup("planner")
	}
	sysBody := plannerSystem(goal, displayDataDir, displayWorkDir)
	if p.wantConstraints() {
		sysBody += constraintBlock(ts) // 操作约束(若有)注入系统提示,框定探索边界
	}
	system, boundary := deferredSystem(sysBody, def)
	// planner 无自身墙钟预算;有 deadline 时把 MaxDuration 夹逼到剩余,让在跑的规划轮在
	// 任务到点时进收尾(因超时→任务超时词,因步数→per-run 词)。
	maxDur, clamped := clampMaxDuration(tc.DeadlineUnix, 0)
	settle := wrapupSettlement("planner", nil)
	if tc.DeadlineUnix > 0 {
		settle = wrapupSettlementForTask("planner", nil, clamped)
	}
	proxyAddr := p.proxyAddr
	if p.proxyAddrFn != nil {
		proxyAddr = p.proxyAddrFn()
	}
	srcID := traffic.SourceIdentity{
		Scope:   "task",
		OwnerID: strconv.FormatInt(taskID, 10),
	}
	webFetchProxy := proxyAddr
	if p.proxyCACert != "" && proxyAddr != "" && taskID > 0 {
		webFetchProxy = traffic.FormatProxyContextURL(proxyAddr, srcID)
	}
	bashEnv := proxyEnv(webFetchProxy, p.proxyCACert)
	if sandboxActive {
		if proxyAddr != "" && p.proxyCACert != "" && sbMgr.Config().ProxyURL != "" {
			bashEnv = sbMgr.ProxyEnvWithURL(traffic.FormatProxyContextURL(sbMgr.Config().ProxyURL, srcID))
		} else {
			bashEnv = sbMgr.ProxyEnv(proxyAddr != "")
		}
	} else if tmpDir != "" {
		bashEnv = append(bashEnv, toolguard.TempEnvForDir(tmpDir)...)
	}
	opts := agentcore.Options{
		Provider:        p.prov,
		SystemPrompt:    system,
		DynamicBoundary: boundary,
		Tools:           append(tools, deepSeekTools(p.webSearch)...),
		DeferredTools:   def.Deferred,
		DisallowedTools: sandboxDisallowedTools(),
		UnlockSet:       def.Unlock,
		PermissionMode:  permission.ModeBypass,
		EnableWebFetch:  true, // 走记录代理留痕；载入代理 CA 验证 MITM 重签的 HTTPS 证书
		WebFetchProxy:   webFetchProxy,
		WebFetchCACert:  p.proxyCACert,
		// 联网搜索(可选)。ddgs 无需 key；brave-free 需 BraveKey；tavily 需 TavilyKey。
		// WebSearchProxy 是独立的出口代理(http/https/socks5)，与记录流量的 MITM 代理无关；空则直连。
		EnableWebSearch:    p.webSearch.Enabled && p.webSearch.Backend != "deepseek",
		WebSearchBackend:   p.webSearch.Backend,
		BraveSearchAPIKey:  p.webSearch.BraveKey,
		TavilySearchAPIKey: p.webSearch.TavilyKey,
		WebSearchProxy:     p.webSearch.Proxy,
		BashEnv:            bashEnv, // Bash 子命令默认走代理+信任 CA+任务隔离临时目录
		WorkingDir:         taskDir,                                // 本任务工作目录 <workDir>/tasks/<taskID>
		MaxTurns:           p.maxTurns, // 0 = unlimited (configurable in agent management)
		MaxDuration:        maxDur,     // 0=不限;有 deadline 时=距 deadline 剩余
		Compaction:         compactionConfig(p.compactionWindow()),
		// 跨唤醒共享的规划待办：让串行链在多轮之间保留（session 是新的，store 不是）。
		Todos: p.todoFor(ts.ID()),
		// 命中【本轮】步数预算→ SDK 跑收尾:把本轮已想清楚的结论落地(该派的 add_intent、
		// 能证的 prove_goal、串行链记 TodoWrite),而非停止规划——planner 之后仍会被反复唤醒。
		// clamped(被任务 deadline 夹逼)时改用 PromptByReason(见 wrapupSettlementForTask)。
		Settlement:   settle,
		NonStreaming: p.nonStreaming(), // 该 profile 选非流式时走 Provider.Complete
		MaxTokens:    p.maxTokens(),    // 0 = 不发上限,由服务端默认值决定
	}
	if p.tx != nil { // persist raw LLM conversation; one accumulating file per task's planner
		opts.Transcript = p.tx
		opts.SessionID = fmt.Sprintf("exp%d-planner", ts.ID())
	}
	// 实验功能:开启后由 noa 接管上下文压缩(归档集中在 <workDir>/noa/<SessionID> 下,持久)。
	noaSession := fmt.Sprintf("exp%d-planner", ts.ID())
	enableNoa(&opts, p.noaEnabledFn, p.workDir, noaSession, noaWarn(noaSession))
	// 态势（刚完成的意图 + 完整图）现在拼进本轮 user 输入（见下方 input）。user 里还有
	// 指令 + 跨唤醒待办（todo 是模型自己的规划便签，可再生，放 user 即可）。
	// 开场白按「本轮有无具体变动」分两种：有变动 → 指向下方【实际变动】块；无变动
	// (心跳定时巡检 / hint / 恢复等) → 别谎称"图发生了变化",转而提示顺带复查在跑意图。
	lead := "Houve alterações concretas (veja abaixo [Alterações reais que dispararam esta rodada]); planeje o próximo passo com base nelas:"
	if len(triggers) == 0 {
		lead = "Esta rodada é uma **inspeção periódica (heartbeat) sem sinal específico de mudança** — o grafo pode não ter mudado. Aproveite para revisar intenções em execução: use steer_work para corrigir rumo se houver estagnação/desvio e kill_work se a direção estiver totalmente errada; em seguida avalie os objetivos e decida se novas frentes são necessárias:"
		if active, err := ts.HasActiveIntent(); err == nil && !active {
			lead = "Esta rodada é uma **inspeção periódica (heartbeat)** e atualmente **não há nenhuma intenção open ou running** — nenhum worker está rodando e não há fila pendente, ou seja, a exploração está parada. Você **precisa** gerar nesta rodada uma ou mais novas intenções distintas das já existentes no grafo que avancem rumo ao objetivo (não gere 0 intenções); avalie primeiro os objetivos com base no panorama abaixo e, se ainda estiverem abertos, despache novas direções imediatamente:"
		}
	}
	input := lead + situational + "\n\nCom base no panorama acima, avalie os objetivos. Quando um objetivo estiver [efetivamente atingido] (entregável obtido / vulnerabilidade-alvo confirmada), marque-o com prove_goal. **Regra inegociável: enquanto houver objetivo não atingido e nenhuma intenção open ou running (frontier_open=0 e running_intents vazio), esta rodada precisa gerar pelo menos uma intenção rumo ao objetivo — gerar 0 intenções paralisa a tarefa. Somente quando já houver intenções open/running em andamento ou todos os objetivos estiverem concluídos você pode encerrar sem novas intenções.**" +
		renderPlannerTodos(opts.Todos.List())
	// MaxDuration 现在会在墙钟到点打断在跑工具并就地进收尾(在活 ctx 上),单轮卡死不再
	// 绕过收尾,无需外部硬 ctx 兜底。ctx 只承载 pause / kill / shutdown。
	_, _, err = captureRun(ctx, opts, input,
		func(r db.Activity) {
			if emit != nil {
				r.Worker = "planner" // planner activity has no intent_id (it generates them)
				emit(r)
			}
		})
	return tsx.GoalMet, tsx.Reason, err
}
