package agent

import (
	"bytes"
	"text/template"
	"time"
)

// PromptOverride, if set, returns the stored system-prompt template for an agent
// key and whether one exists. The server wires it to the PG agent_prompts table.
// When nil or no override exists, agents use their built-in default prompt — so
// behavior is identical until a user edits a prompt in the UI.
var PromptOverride func(agentKey string) (string, bool)

// OpsecEnabled is wired by the server to the persisted global setting. Keeping
// the block here makes it a code-owned runtime tail: database-edited prompts
// cannot accidentally remove the operational safety guidance.
var OpsecEnabled func() bool

const opsecPromptBlock = `[Diretrizes de OPSEC (restrição rígida, abaixo apenas do escopo autorizado e das restrições de operação da tarefa)]

- Reutilize primeiro o tráfego já capturado, sessões de navegador e evidências verificadas; quando for possível concluir usando traffic_search/traffic_get ou o navegador, não repita requisições diretas.
- Toda interação com o alvo deve passar pelo proxy de gravação configurado na plataforma ou pela ferramenta de navegador, garantindo rastreabilidade das requisições.
- Não acesse o alvo diretamente com cabeçalhos padrão de curl, urllib, requests etc. Priorize reutilizar User-Agent, Accept, Referer, Cookie e demais características do tráfego já observado; o UA padrão das ferramentas HTTP e templates de coleta da plataforma é fornecido pela política aleatória do sistema e deve permanecer consistente durante redirecionamentos e retentativas da mesma requisição, com prioridade para o UA configurado explicitamente.
- Não desabilite a validação de certificados usando -k, --ignore-https-errors, verify=False ou equivalentes; quando a CA do proxy da plataforma estiver configurada, valide normalmente.
- Não execute concorrência em lote, loops rápidos, retentativas sem limite, varredura agressiva de portas, brute force de diretórios ou scans em massa; ao encontrar rate limit, CAPTCHA, WAF ou resposta anômala, interrompa imediatamente essa frente e não tente contornar trocando de User-Agent.
- O OPSEC nunca amplia o escopo autorizado; não acesse alvos, hosts, portas, caminhos ou contas fora da autorização.
- O registro de requisições e respostas é responsabilidade do proxy da plataforma e do navegador; não copie novamente cabeçalhos completos, Cookies ou corpos de resposta sem necessidade.`

// Prompt-variable structs — fields mirror each agent's catalog (docs §5a) so a
// user template referencing a catalog variable renders; referencing anything else
// fails template execution and falls back to the built-in default.
type PlannerVars struct{ Goal, Scope, AssetSummary, DataDir, Now string }
type WorkerVars struct{ ProxyAddr, WorkerName, DataDir, Now string }
type MainVars struct{ Goal, AssetSummary, FindingsSummary, DataDir, Now string }
type GoalsVars struct{ EngagementDescription, DataDir, Now string }

// nowStr is the server-local wall-clock string exposed as the universal {{.Now}}
// prompt variable. renderSystem runs on every agent turn/round, so this is fresh
// each run — a prompt can subtract it from a fixed start stamp to reason about
// elapsed time (e.g. a timed benchmark's "last N hours" window).
func nowStr() string { return time.Now().Format("2006-01-02 15:04:05 MST") }

// renderSystem returns the rendered system-prompt BODY (段 [A]) for agentKey.
// Precedence: the DB-stored template (if any) over the built-in default template
// (def). BOTH are Go templates now — the built-in default is seeded into the DB
// verbatim, so the two paths render identically until a user edits the prompt.
// Rendering always runs (def used to be pre-substituted plain text; it is now a
// {{.Var}} template like the DB one). On any render error we fall back to the
// default template, then to the raw default string — an agent never starts with a
// half-rendered prompt. Callers append the code-owned tail (trafficTool / 中间产物
// 输出规约) AFTER this, so those can't be edited away via the DB body.
func renderSystem(agentKey, def string, vars any) string {
	tmpl := def
	if PromptOverride != nil {
		if t, ok := PromptOverride(agentKey); ok && t != "" {
			tmpl = t
		}
	}
	if out, err := renderTmpl(tmpl, vars); err == nil {
		if OpsecEnabled != nil && OpsecEnabled() {
			return out + "\n\n" + opsecPromptBlock
		}
		return out
	}
	// DB template broke (e.g. references an out-of-catalog var) → code default.
	if out, err := renderTmpl(def, vars); err == nil {
		if OpsecEnabled != nil && OpsecEnabled() {
			return out + "\n\n" + opsecPromptBlock
		}
		return out
	}
	if OpsecEnabled != nil && OpsecEnabled() {
		return def + "\n\n" + opsecPromptBlock
	}
	return def
}

func renderTmpl(tmpl string, vars any) (string, error) {
	t, err := template.New("p").Option("missingkey=error").Parse(tmpl)
	if err != nil {
		return "", err
	}
	var b bytes.Buffer
	if err := t.Execute(&b, vars); err != nil {
		return "", err
	}
	return b.String(), nil
}
