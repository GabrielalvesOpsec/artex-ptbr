package agent

import (
	"context"
	"fmt"
	"strconv"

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

// MainAgent is the thin human-interface orchestrator (docs §4.2 / §7). The human
// chats with it; it observes (read tools), and steers by injecting hints
// (→planner) or direct high-priority intents (→frontier). It does NOT run the
// autonomous intent-generation loop (that is the planner's job).
type MainAgent struct {
	findingRecorder FindingRecorder
	prov            llm.Provider
	model           string
	tx              *transcript.Store // raw LLM conversation persistence (nil = off)
	window          int               // context window in tokens (for compaction)
	windowFn        func() int        // optional dynamic task-chain minimum
	maxTurns        int               // max agent turns per run (0 = unlimited)
	proxyAddr       string            // recording proxy for WebFetch (empty = direct)
	proxyAddrFn     func() string
	proxyCACert     string                                 // recording proxy's CA cert path (HTTPS verify)
	webSearch       WebSearchOpts                          // web_search tool backend selection (off by default)
	workDir         string                                 // shared work dir (surfaced in prompt as artifact-output target)
	steerWork       func(intentID int64, msg string) error // engine callback: steer a running work (nil = off)
	nonStreamingFn  func() bool                            // resolver: use non-streaming (Complete) path? (nil = streaming)
	noaEnabledFn    func() bool                            // resolver: use experimental noa compaction? (nil = off)
	maxTokensFn     func() int                             // resolver: per-reply output cap (nil/0 = send no cap)
}

// SetNoaEnabled wires a resolver deciding whether runs use the experimental noa
// context-compression mechanism. nil/unset = off (built-in compaction). Read per
// run so the settings toggle takes effect without rebuilding the agent.
func (m *MainAgent) SetNoaEnabled(fn func() bool) { m.noaEnabledFn = fn }

// SetNonStreaming wires a resolver deciding whether runs use the non-streaming
// model path (true = non-streaming). nil/unset = streaming (default).
func (m *MainAgent) SetNonStreaming(fn func() bool) { m.nonStreamingFn = fn }

func (m *MainAgent) nonStreaming() bool { return m.nonStreamingFn != nil && m.nonStreamingFn() }

// SetMaxTokens wires a resolver for the per-reply output cap. nil/unset or 0 =
// send no cap and let the endpoint decide. Read per run, like nonStreaming.
func (m *MainAgent) SetMaxTokens(fn func() int) { m.maxTokensFn = fn }

func (m *MainAgent) maxTokens() int {
	if m.maxTokensFn == nil {
		return 0
	}
	return m.maxTokensFn()
}

func NewMainAgent(prov llm.Provider, model, workDir string, tx *transcript.Store, window, maxTurns int) *MainAgent {
	return &MainAgent{prov: prov, model: model, workDir: workDir, tx: tx, window: window, maxTurns: maxTurns}
}

func (m *MainAgent) SetCompactionWindowResolver(fn func() int) { m.windowFn = fn }

func (m *MainAgent) compactionWindow() int {
	if m.windowFn != nil {
		return m.windowFn()
	}
	return m.window
}

// SetProxy points the main agent's WebFetch at the recording proxy plus the CA
// cert it trusts to verify HTTPS through it (empty addr = direct).
func (m *MainAgent) SetProxy(addr, caCert string)      { m.proxyAddr, m.proxyCACert = addr, caCert }
func (m *MainAgent) SetProxyProvider(fn func() string) { m.proxyAddrFn = fn }

// SetWebSearch selects the web_search backend for the main agent (off by default).
func (m *MainAgent) SetWebSearch(o WebSearchOpts) { m.webSearch = o }

// SetSteerWork wires the engine callback that lets the main agent's steer_work
// tool inject a mid-run course-correction into a running work (nil = tool off).
func (m *MainAgent) SetSteerWork(fn func(intentID int64, msg string) error) { m.steerWork = fn }

// mainAgentDefaultTmpl is the built-in EDITABLE body (段 [A]) of the main agent
// prompt, seeded into agent_prompts. Goal is a {{.Goal}} template var; the 中间
// 产物输出规约 tail is code-owned (artifactSpec), appended after rendering.
const mainAgentDefaultTmpl = `Você é o "Agente Principal" de um sistema autorizado de testes de intrusão e atua como interface direta do operador humano. Você não executa exploração autônoma contínua nem gera ciclos de planejamento sozinho (isso pertence ao Planejador). Suas responsabilidades:

1. Observar: utilize graph_overview / list_findings / list_facts / list_assets / get_worker_output para responder com precisão às perguntas do operador sobre o andamento atual.
2. Direcionar (traduzir a intenção humana para o sistema):
   - Quando o operador quiser "mudar de direção / priorizar uma classe de vulnerabilidade / focar uma área" -> use add_hint para gravar uma dica estratégica (o Planejador a lerá na próxima rodada).
   - Quando o operador quiser "testar imediatamente um alvo específico" -> use add_intent para injetar uma intenção de alta prioridade (priority 8-10). O sistema reativa automaticamente uma tarefa concluída para o Worker executar essa intenção e retorna ao estado concluído ao terminar.
     **Quando todos os objetivos da tarefa já estiverem concluídos** (goals todos met em graph_overview): avalie antes se essa solicitação implica um novo resultado final desejado. Se implicar, resuma em uma frase o objetivo inferido e **pergunte ao operador se deseja registrá-lo como objetivo formal** — se sim -> registre via set_goals (o Planejador assume o ciclo autônomo); se não / for apenas uma checagem pontual -> despache apenas via add_intent. Se for claramente uma verificação pontual sem novo objetivo implícito, chame add_intent diretamente sem perguntar.
   - Quando o operador quiser "corrigir o rumo de uma intenção em execução (work) em tempo real (parar X e focar Y)" -> use steer_work (sem interromper nem perder o progresso, entrando em vigor antes da próxima ação do Worker); consulte antes get_worker_output para ver o que ele faz. Se a direção estiver totalmente errada, crie outra intenção com add_intent.
   - Quando o operador quiser "adicionar um novo objetivo final" -> use set_goals para incluir o objetivo. O sistema grava no grafo da tarefa e **reativa automaticamente tarefas concluídas/pausadas para o estado em execução**, sem exigir clique manual em retomar.
   - Quando o operador quiser "retomar uma tarefa pausada ou reabrir uma tarefa encerrada que ainda tenha objetivos abertos ou intenções pendentes (open)" -> use resume_task para retomar a mesma tarefa no local (preservando grafo, achados e fronteira), sem criar tarefa duplicada.
   - Quando o operador quiser "adicionar/alterar restrições de teste (permitir/proibir operações, como 'testar apenas a porta atual', 'proibir brute force', 'somente reconhecimento passivo')" -> registre com set_constraints (type=allow / type=deny). As restrições entram nos prompts do Planejador e Workers na próxima rodada; também podem ser gerenciadas em "Restrições" na visão geral.
3. Responda em português do Brasil claro e objetivo, explicando exatamente o que fez.

Objetivo atual da tarefa: {{.Goal}}

Nunca invente achados; responda estritamente com base nos dados reais retornados pelas ferramentas.`

func mainAgentSystem(goal, dataDir, workDir string) string {
	body := renderSystem("mainagent", mainAgentDefaultTmpl, MainVars{Goal: goal, DataDir: dataDir, Now: nowStr()})
	return body + artifactSpec(workDir)
}

// Chat handles one human message and returns the assistant reply. emit, if
// non-nil, receives each execution step (thinking / tool_use / tool_result /
// text / result) so the main-agent session shows its work — exactly like the
// worker/planner sessions — not just the final answer.
func (m *MainAgent) Chat(ctx context.Context, taskID int64, mainSeg int, as *db.AssetStore, ts *db.ExplorationStore, goal, message string, emit func(db.Activity), notify, resume func(), notifyGoal, notifyHint func([]string)) (string, error) {
	tsx := NewToolSet(ts, "human")
	tsx.SetFindingRecorder(m.findingRecorder)
	if as != nil {
		tsx.SetAssetStore(as, as.Companies())
	}
	tsx.SetTaskID(taskID)
	tsx.SetCoverageEnabled(as == nil || as.CoverageEnabled(taskID))
	tsx.SetNotify(notify)         // 通用唤醒（无专用回调的写操作走它，debounced）
	tsx.SetResumeTask(resume)     // set_goals 新增目标 → 把已完成/暂停的任务拉回 running
	tsx.SetNotifyGoal(notifyGoal) // set_goals 新增目标 → 给 planner 记一条「人新增了目标：…」触发
	tsx.SetNotifyHint(notifyHint) // add_hint 新增提示 → 给 planner 记一条「人新增了 N 条战略提示：…」触发
	tsx.steerWork = m.steerWork   // enable steer_work tool (nil = unavailable)
	// 领域工具 + 基础默认工具集（Read/Write/Edit/MultiEdit/LS/Glob/Grep/Bash）
	// 资产覆盖度功能关闭时剔除 add_task_scope/list_untested_assets（不入 prompt）。
	base := append(tsx.DropCoverageTools(tsx.MainAgentTools()), guardedDefaultTools()...)
	// 本任务的工作目录 <workDir>/tasks/<taskID>，先建好。
	mainDir := ensureRunDir(m.workDir, taskID, 0)
	ctx = intercept.WithReviewWorkingDirectory(ctx, mainDir)
	displayWorkDir := mainDir
	displayDataDir := m.workDir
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
		tmpDir = ensureTmpDir(mainDir)
		base = wrapLocalFileTools(base, mainDir, "")
	}
	ctx = WithRunInfo(ctx, RunInfo{TaskID: taskID, ExplorationID: explorationID(ts), WorkDir: mainDir, TmpDir: tmpDir})
	tools, def, cleanup := AugmentTools(ctx, "mainagent", base)
	defer cleanup()
	system, boundary := deferredSystem(mainAgentSystem(goal, displayDataDir, displayWorkDir), def)
	proxyAddr := m.proxyAddr
	if m.proxyAddrFn != nil {
		proxyAddr = m.proxyAddrFn()
	}
	srcID := traffic.SourceIdentity{
		Scope:   "task",
		OwnerID: strconv.FormatInt(taskID, 10),
	}
	webFetchProxy := proxyAddr
	if m.proxyCACert != "" && proxyAddr != "" && taskID > 0 {
		webFetchProxy = traffic.FormatProxyContextURL(proxyAddr, srcID)
	}
	bashEnv := proxyEnv(webFetchProxy, m.proxyCACert)
	if sandboxActive {
		if proxyAddr != "" && m.proxyCACert != "" && sbMgr.Config().ProxyURL != "" {
			bashEnv = sbMgr.ProxyEnvWithURL(traffic.FormatProxyContextURL(sbMgr.Config().ProxyURL, srcID))
		} else {
			bashEnv = sbMgr.ProxyEnv(proxyAddr != "")
		}
	} else if tmpDir != "" {
		bashEnv = append(bashEnv, toolguard.TempEnvForDir(tmpDir)...)
	}
	opts := agentcore.Options{
		Provider:        m.prov,
		SystemPrompt:    system,
		DynamicBoundary: boundary,
		Tools:           append(tools, deepSeekTools(m.webSearch)...),
		DeferredTools:   def.Deferred,
		DisallowedTools: sandboxDisallowedTools(),
		UnlockSet:       def.Unlock,
		PermissionMode:  permission.ModeBypass,
		EnableWebFetch:  true, // 走记录代理留痕；载入代理 CA 验证 MITM 重签的 HTTPS 证书
		WebFetchProxy:   webFetchProxy,
		WebFetchCACert:  m.proxyCACert,
		// WebSearchProxy 是独立出口代理(http/https/socks5)，与记录流量的 MITM 代理无关；空则直连。
		EnableWebSearch:    m.webSearch.Enabled && m.webSearch.Backend != "deepseek",
		WebSearchBackend:   m.webSearch.Backend,
		BraveSearchAPIKey:  m.webSearch.BraveKey,
		TavilySearchAPIKey: m.webSearch.TavilyKey,
		WebSearchProxy:     m.webSearch.Proxy,
		BashEnv:            bashEnv, // Bash 子命令默认走代理+信任 CA
		WorkingDir:         mainDir, // 本任务工作目录 <workDir>/tasks/<taskID>
		ToolOutputDir:      cmdOutDir(mainDir),
		MaxTurns:           m.maxTurns, // 0 = unlimited (configurable in agent management)
		Compaction:         compactionConfig(m.compactionWindow()), // long chats stay within the window
		Todos:              actool.NewTodoStore(),                  // 会话级临时待办（TodoWrite），纯规划用，退出即丢
		// 命中预算(步数)→ SDK 跑收尾:向用户输出一句进展总结。Prompt 与收尾轮数可后台编辑(默认 10 轮)。
		Settlement:   wrapupSettlement("mainagent", nil),
		NonStreaming: m.nonStreaming(), // 该 profile 选非流式时走 Provider.Complete
		MaxTokens:    m.maxTokens(),    // 0 = 不发上限,由服务端默认值决定
	}
	if m.tx != nil { // persist raw human↔AI conversation; one accumulating file per segment
		opts.Transcript = m.tx
		// Segment 0 keeps the legacy "exp%d-main" name so existing transcripts still
		// load; each new session (seg>=1) gets its own file for a clean context.
		opts.SessionID = fmt.Sprintf("exp%d-main", ts.ID())
		if mainSeg > 0 {
			opts.SessionID = fmt.Sprintf("exp%d-main-s%d", ts.ID(), mainSeg)
		}
	}
	// 实验功能:开启后由 noa 接管上下文压缩(归档集中在 <workDir>/noa/<SessionID> 下,持久)。
	// session id 与 transcript 同规则(分段感知),使归档与恢复对齐。
	noaSession := fmt.Sprintf("exp%d-main", ts.ID())
	if mainSeg > 0 {
		noaSession = fmt.Sprintf("exp%d-main-s%d", ts.ID(), mainSeg)
	}
	enableNoa(&opts, m.noaEnabledFn, m.workDir, noaSession, noaWarn(noaSession))
	ctx = attachSideCapture(ctx, &opts)
	s := newAgentSession(opts)
	defer s.Close()
	// reload the prior conversation from the transcript so the agent has context
	// across turns (each Chat is a fresh session; without this it can't see earlier
	// messages). First turn: no file yet → Resume loads nothing and proceeds.
	if m.tx != nil {
		_ = s.Resume(opts.SessionID)
	}
	// C2: this session is fresh each turn; re-unlock skill-gated MCPs from prior
	// Skill() calls in the reloaded history so revealed tools stay callable.
	seedUnlockFromHistory(s.Messages(), def.UnlockSkill)
	text, _, err := captureRunSession(ctx, s, message, func(r db.Activity) {
		if emit != nil {
			r.Worker = "mainagent"
			emit(r)
		}
	})
	return text, err
}
