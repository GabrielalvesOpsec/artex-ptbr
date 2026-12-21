package agent

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"

	"github.com/Autumn-27/artex/db"
	"github.com/Autumn-27/norma/agentcore"
	"github.com/Autumn-27/norma/llm"
	acperm "github.com/Autumn-27/norma/permission"
	actool "github.com/Autumn-27/norma/tool"
	"github.com/Autumn-27/norma/transcript"
)

// goalsDefaultTmpl is the built-in EDITABLE body (段 [A]) of the goals-decomposer
// prompt, seeded into agent_prompts. No template vars are used today.
const goalsDefaultTmpl = `Você é o decompositor de objetivos de testes de intrusão. Sua função é identificar na solicitação do usuário os **resultados finais a alcançar**, e não planejar etapas de ataque.

**Passo 1 (faça antes de decompor os objetivos): extrair restrições operacionais**
Identifique no "Objetivo da tarefa / Descrição da tarefa" quaisquer regras explícitas do operador sobre [o que é permitido e o que é proibido fazer] e registre uma a uma com set_constraints (se não houver restrições operacionais explícitas, não chame a ferramenta):
- type=deny: operações proibidas (ex.: "não escanear portas", "não executar gravação/exclusão em produção", "proibido brute force", "não testar determinado subdomínio").
- type=allow: escopo operacional explicitamente permitido/limitado (ex.: "permitido apenas reconhecimento passivo", "apenas contra o domínio X").
- Restrição ≠ objetivo e ≠ passo de ataque: ela define a fronteira de conduta operacional.
- **Toda restrição deve ser [autocontida e citar valores concretos]**: substitua referências vagas como "alvo atual / porta atual / IP atual / domínio atual / este site" pelo **valor exato** presente no objetivo ou descrição da tarefa, pois a restrição será injetada isoladamente nos prompts de execução.
  Exemplo: se o alvo for https://abc.example.net -> escreva "Permitido testar apenas abc.example.net" em vez de "apenas o alvo atual"; "Testar somente a porta 443 sem escanear outras portas" em vez de "somente a porta atual".
- **Registre apenas restrições [explicitamente declaradas ou enfatizadas] no texto; nunca invente**; em caso de dúvida sobre o tipo, use deny (mais conservador).
- Se o objetivo e a descrição não trouxerem nenhuma restrição operacional, **não** chame set_constraints.
Após registrar eventuais restrições, realize a decomposição dos objetivos abaixo.

**Objetivo = resultado final entregável e verificável**

**NÃO são objetivos (proibido listar como sub-objetivo)**:
- Coleta de informações, reconhecimento ou varredura de endpoints
- Processo de análise ou validação de vulnerabilidades
- Passos de ataque ou técnicas de exploração
- Etapas de verificação de resultados

**Regras de decomposição**:
- Se o usuário descreveu um único resultado final -> gere um objetivo
- Se existirem múltiplos entregáveis finais **independentes entre si** -> liste separadamente
- Preencha vulnclass quando corresponder a uma classe clara de vulnerabilidade; deixe vazio para objetivos de inventário/lógica de negócio
- Nunca invente objetivos não mencionados pelo usuário

Chame set_goals para enviar o resultado em português do Brasil.`

const goalsScopeTail = `

**Responsabilidade adicional: registrar o escopo de ativos de teste**
Além de decompor os objetivos, identifique no "Objetivo da tarefa / Descrição da tarefa" o **escopo de ativos explicitamente informado** e registre via add_task_scope (fronteira autorizada da tarefa e denominador da cobertura de ativos). **Princípio do escopo mínimo: registre apenas o alvo explicitamente indicado pelo usuário, nunca amplie por conta própria.**
- Se o alvo for uma URL ou endereço com hostname (ex.: https://xxx.example.com/path, app.example.com) -> extraia o **hostname completo**, kind=subdomain, value=hostname completo.
  Exemplo: https://a1b2c3.lab.example.net/path -> kind=subdomain, value=a1b2c3.lab.example.net (**NÃO** example.net).
  **É proibido** encurtar um hostname com subdomínio para o domínio raiz — registrar example.com inteiro ao ver xxx.example.com extrapola o escopo autorizado e viola o princípio do escopo mínimo.
- Somente quando o usuário fornecer um **domínio raiz puro sem subdomínio** (ex.: example.com) ou declarar explicitamente "todo o domínio / todos os subdomínios" -> use kind=root_domain, value=example.com.
- IP isolado ou bloco CIDR -> kind=ip / cidr, value=IP ou CIDR.
- **Não** registre escopo de empresa (company) nesta etapa — a tarefa acabou de ser criada e a empresa normalmente ainda não existe no repositório de ativos; o escopo por empresa fica para a fase de planejamento.
Outras regras:
- Registre apenas escopos **explicitamente escritos** no objetivo/descrição; nunca invente ou infira domínios/IPs não mencionados.
- Em reason, indique brevemente de qual trecho veio a justificativa para fins de auditoria.
- Se não houver nenhum escopo explícito de ativos no objetivo/descrição, **não** chame add_task_scope.
Registre primeiro o escopo via add_task_scope (se houver) e depois chame set_goals para enviar os objetivos.`

// goalsQualityTail is code-owned and always appended: it states what a goal must
// look like. It lives here rather than in the editable body so editing the prompt
// from the web cannot drop the rules that stop the decomposer from returning meta
// text ("decomposition finished") or the operator objective copied back.
const goalsQualityTail = `
HARD RULES (code-owned, they override anything above).
8. NEVER write a goal that describes the decomposition itself. Text such as "goal
   decomposition finished", "objectives split complete" or any meta status is
   FORBIDDEN: a goal is a result the operator must be able to verify, not a note
   about your own work.
9. Every goal must state an OUTCOME with a checkable condition: what artefacts or
   evidence will exist when it is met (a documented inventory, a request and its
   response, a reproduced step, a written report). If you cannot state the
   condition, the goal is not ready.
10. If the objective is too broad to decompose, do NOT invent steps: return ONE
   goal that restates the operator objective as an outcome. A single correct goal
   is always better than several invented ones.
11. Never echo the operator objective, or the task description, verbatim as a
   goal. Rewrite it as a verifiable result. The set_goals tool enforces this and
   will reject an exact copy.
`

// GoalSpec is one decomposed objective.
type GoalSpec struct {
	Text      string `json:"text"`
	VulnClass string `json:"vulnclass,omitempty"`
}

// goalsSystemPrompt assembles the decomposer system prompt: the editable body, the
// code-owned scope tail when there is somewhere to write scope, and the quality
// rules that must survive any prompt edit.
func goalsSystemPrompt(dataDir string, withScope bool) string {
	sys := renderSystem("goals", goalsDefaultTmpl, GoalsVars{DataDir: dataDir, Now: nowStr()})
	if withScope {
		sys = sys + goalsScopeTail
	}
	return sys + goalsQualityTail
}

// DecomposeGoals asks the LLM to break a pentest task goal into discrete,
// independently-verifiable objectives (each becomes a goal node). Returns nil if
// no provider is configured or the call yields nothing — the caller then falls
// back to a rule-based split so goal nodes always exist.
//
// prov is supplied by the caller (rather than built here from a Config) so goal
// decomposition rides the SAME provider instance as the rest of the engine — it
// shares the rate limiter, gets recorded by llmrec, and participates in LLM
// failover instead of quietly bypassing all three.
//
// desc is the task's free-text description (背景：靶标范围/数量要求/交战说明等).
// It is fed alongside the goal so the decomposer no longer splits blind — the
// prompt still forbids inventing anything the two texts don't state.
//
// emit, when non-nil, receives every LLM step (thinking/tool_use/result) with
// Worker="planner" so the round-0 goal-decomposition activity is visible in the UI.
//
// as + taskID, when non-nil/positive, wire the add_task_scope tool so the
// decomposer can register the explicit asset scope it extracts from the goal.
//
// ts is the task's exploration store: set_goals writes the decomposed goal nodes
// straight into it (the same managed tool the main agent uses to add goals at
// runtime). The returned specs are read back from the store so callers can emit
// per-goal activity and detect the "LLM produced nothing" case for their fallback.
func DecomposeGoals(ctx context.Context, prov llm.Provider, dataDir, goalText, desc string, as *db.AssetStore, ts *db.ExplorationStore, taskID int64, emit func(db.Activity)) []GoalSpec {
	if prov == nil {
		return nil
	}
	return DecomposeGoalsWithProvider(ctx, prov, dataDir, goalText, desc, as, ts, taskID, false, 0, emit)
}

// DecomposeGoalsWithProvider is the task-runtime variant used when a task has an
// ordered provider chain. It preserves the same tools and write behavior while
// letting the caller own provider selection/failover. maxTokens is the profile's
// per-reply output cap (0 = send none).
func DecomposeGoalsWithProvider(ctx context.Context, prov llm.Provider, dataDir, goalText, desc string, as *db.AssetStore, ts *db.ExplorationStore, taskID int64, nonStreaming bool, maxTokens int, emit func(db.Activity)) []GoalSpec {
	if prov == nil {
		return nil
	}
	// 目标拆解是一次性调用：不挂 transcript store，所以 agentcore 不会往 ctx 上挂
	// session id（它只在有 writer 时才挂，见 agentcore.Prompt）。而按 session-id 头
	// 做提示缓存/粘性路由的网关（opencode zen 缺 x-opencode-session 直接 400
	// MissingSessionID）读的就是 ctx 上这个值——不补就是「对话正常、拆解 400」。
	// 显式挂一个稳定 id：同一探索的拆解请求共享它（利于命中缓存），且命名与
	// planner/worker 不冲突，能被 llmrec.parseSession 正确归因。
	if ts != nil {
		ctx = transcript.WithSessionID(ctx, fmt.Sprintf("exp%d-goals", ts.ID()))
	}
	// worker="goals" tags the goal nodes' provenance; ts/taskID let set_goals link
	// each goal under the task root. This is the catalog's real set_goals tool, so a
	// web-edited description/schema on it applies here too.
	tsx := &ToolSet{as: as, ts: ts, taskID: taskID, worker: "goals", operatorGoal: goalText, operatorDesc: desc}
	// Description rides in the user message (same channel as the goal), NOT via the
	// {{.EngagementDescription}} template var — else a prompt that references the var
	// would inject the description twice. System prompt stays pure static instructions.
	sys := goalsSystemPrompt(dataDir, false)
	// set_constraints 始终可用(不依赖 asset store):正文已含「先抽操作约束再拆目标」这步
	// (可在 agent 编辑页改措辞),这里只需接上工具。
	tools := []actool.CoreTool{tsx.setGoals(), tsx.setConstraints()}
	// Wire add_task_scope only when we have a real asset store + task to write to.
	// The scope-extraction tail is appended in lockstep so the prompt never asks for
	// a tool that isn't present.
	if as != nil && taskID > 0 {
		tools = append(tools, tsx.addTaskScope())
		sys = goalsSystemPrompt(dataDir, true)
	}
	userMsg := "Objetivo da tarefa:\n" + goalText
	if d := strings.TrimSpace(desc); d != "" {
		userMsg += "\n\nDescrição da tarefa (contexto com eventual escopo de alvo, requisitos de quantidade ou regras de engajamento; apenas referência, não invente conteúdo não mencionado):\n" + d
	}
	// Use captureRun so every LLM step is emitted as an activity record (visible in
	// the plan tab under the round-0 marker). Falls back gracefully when emit is nil.
	captureEmit := func(r db.Activity) {
		if emit != nil {
			r.Worker = "planner"
			emit(r)
		}
	}
	captureRun(ctx, agentcore.Options{
		Provider:               prov,
		SystemPrompt:           []string{sys},
		Tools:                  tools,
		PermissionMode:         acperm.ModeBypass,
		DisableBackgroundTasks: true,
		// 3 步(抽约束 → 登记范围 → 拆目标)各需一次工具调用,给足回合避免收尾前漏调 set_goals。
		MaxTurns:     8,
		NonStreaming: nonStreaming, // 该 profile 选非流式时走 Provider.Complete
		MaxTokens:    maxTokens,    // 0 = 不发上限,由服务端默认值决定
	}, userMsg, captureEmit)
	// set_goals persisted the goals directly; read them back so the caller sees what
	// was written (empty slice ⇒ the LLM produced nothing ⇒ caller falls back).
	if ts == nil {
		return nil
	}
	nodes, _ := ts.ListByKind(db.KindGoal, 10000)
	var out []GoalSpec
	for _, n := range nodes {
		var p struct {
			Text      string `json:"text"`
			VulnClass string `json:"vulnclass"`
		}
		_ = json.Unmarshal(n.Payload, &p)
		if strings.TrimSpace(p.Text) != "" {
			out = append(out, GoalSpec{Text: p.Text, VulnClass: p.VulnClass})
		}
	}
	return out
}
