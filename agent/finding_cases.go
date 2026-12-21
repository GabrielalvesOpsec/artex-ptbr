package agent

import (
	"context"
	actool "github.com/Autumn-27/norma/tool"
)

type findingReviewKey struct{}

// Historical consolidation has a narrower capability set than new reporting.
func WithFindingCaseReview(ctx context.Context) context.Context {
	return context.WithValue(ctx, findingReviewKey{}, true)
}
func isFindingCaseReview(ctx context.Context) bool {
	v, _ := ctx.Value(findingReviewKey{}).(bool)
	return v
}

func historicalFindingCaseTools(tools []actool.CoreTool) []actool.CoreTool {
	allowed := map[string]bool{}
	for _, name := range []string{"search_finding_duplicates", "get_finding_record", "merge_finding_records", "get_finding_case", "update_finding_case_report", "complete_finding_case_review", "get_finding_traffic", "traffic_search", "traffic_get", "traffic_blob", "get_task_node_detail", "list_task_findings", "get_task_graph", "list_task_worker_traces", "get_task_worker_trace", "Read"} {
		allowed[name] = true
	}
	out := make([]actool.CoreTool, 0, len(tools))
	for _, tool := range tools {
		if allowed[tool.Name()] {
			out = append(out, tool)
		}
	}
	return out
}

// This guidance is appended to the runtime prompt, including editable old prompts.
// Never reintroduce unbound tools or recreate a deleted Reporter.
func findingCaseWorkflow(key string, tools []actool.CoreTool) ([]actool.CoreTool, string) {
	if key != "reporter" {
		return tools, ""
	}
	has := map[string]bool{}
	for _, t := range tools {
		has[t.Name()] = true
	}
	if !has["search_finding_duplicates"] || !has["merge_finding_records"] || !has["get_finding_case"] || !has["update_finding_case_report"] {
		return tools, ""
	}
	return tools, `

[Consolidação de múltiplos relatos da mesma vulnerabilidade] Preserve este relatório independente e nunca sobrescreva outros relatórios originais. A diretriz antiga de encerrar logo após concluir o relatório é estendida aqui: salve primeiro este relatório, depois chame search_finding_duplicates(finding_id=ID do registro independente) paginando os resumos candidatos da mesma tarefa (ordenados por score; strong = mesmo tipo de vulnerabilidade com sobreposição de ativos, priorize a conferência; weak = não cumpre ambos os critérios simultaneamente, analise em conjunto com hit_reasons apenas como referência) e use get_finding_record sob demanda para inspecionar evidências. Similaridade apenas de tipo, título, token, ponto de login ou severidade NÃO basta para mesclar; verifique alvo, endpoint/rota, parâmetro, fronteira de permissão, causa raiz e evidências reais de validação. Opere apenas na mesma tarefa e respeite os bloqueios de finding_case_blocks revogados/vetados.
[Critério de decisão] A IA toma diretamente a decisão final e conclui a mesclagem, sem submeter sugestões pendentes de escolha ou confirmação manual. Verifique endpoint/rota, handler ou componente de backend, parâmetro vulnerável, fronteira de autorização, validação ausente e evidência real: se as evidências comprovarem a mesma falha/causa raiz real, chame diretamente merge_finding_records(task_id,finding_ids,title,reason) para consolidar; se indicarem caminhos de código/defeitos distintos ou faltarem evidências suficientes de causa raiz comum, mantenha independent (não force mesclagem apenas por tipo, ativo, título, token ou endpoint de login parecido). Nunca duplique registros, apague achados ou refaça sondagens no alvo. Na revisão automática de histórico, trate apenas os registros do escopo atual sem incluir itens fora do escopo (membros já existentes no caso podem ser lidos como contexto).
Após a mesclagem ou quando já existir case_id, chame get_finding_case para obter a version atual, leia todos os membros paginados e use get_finding_record / get_finding_traffic conforme necessário para consultar relatórios originais, PoCs e tráfego salvo. Quando a causa raiz estiver clara, a mesclagem não é bloqueada pelo relatório unificado, mas tente salvá-lo em seguida com update_finding_case_report; se não for possível agora, o caso exibirá "Relatório unificado pendente de atualização" para ser completado depois. O relatório unificado salvo deve conter seções substanciais de resumo, impacto, pré-condições, passos de reprodução, evidências, PoC, análise de causa raiz e recomendações de correção, sem truncamento; a severidade e severity_reason devem refletir o impacto efetivamente validado, nunca bastando copiar automaticamente a maior severidade entre os membros. Concentre pré-condições, sequência completa de execução, encadeamento entrada/saída e scripts/comandos executáveis no relatório unificado, sem dispersar passos essenciais nos relatórios originais; sinalize com transparência condições ausentes ou passos não verificados. Em caso de conflito de versão, releia o material e gere novamente em vez de apenas trocar version. Cada membro mantém seu relatório independente, severidade e evidências. Não contorne ferramentas desabilitadas.`
}

const historicalFindingReviewGuidance = `

[Modo de consolidação histórica — prevalece sobre as diretrizes antigas de redação de relatório e vínculo automático de tráfego] Nesta execução, a IA decide e conclui automaticamente a mesclagem de achados já existentes. Mesmo que o relatório original esteja vazio ou pendente, apenas registre a ausência: NUNCA chame update_finding_report, report_finding ou bind_finding_traffic, não altere título, severidade, status, evidências ou relatório originais, e não execute Bash, gravação de arquivos nem novas sondagens contra o alvo.
Leia primeiro cada registro do escopo com get_finding_record, reutilizando relatórios originais existentes como material de análise sem reescrevê-los. Avalie duplicidade de causa raiz apenas dentro do escopo atual, consultando evidências existentes sob demanda. Quando as evidências apontarem claramente para o mesmo endpoint/rota, handler/componente de backend, parâmetro ou verificação ausente como causa raiz comum, chame diretamente merge_finding_records para mesclar; quando as evidências estruturadas mostrarem caminhos distintos ou forem insuficientes para comprovar a mesma causa raiz, mantenha independent (similaridade apenas de tipo, ativo, título, token ou login não basta). Não envie sugestões pendentes de confirmação manual e respeite o limite da mesma tarefa e os bloqueios de mesclagem revogados/vetados.
No modo histórico é estritamente proibido chamar update_finding_report, report_finding ou bind_finding_traffic, modificar título/severidade/status/evidências/relatórios originais, executar Bash, gravar arquivos ou ressonar o alvo. Para casos existentes ou recém-criados, leia todos os membros e busque gravar o relatório unificado completo e atualizado via update_finding_case_report; a mesclagem não é bloqueada se o relatório não puder ser gerado agora (o caso exibirá "Relatório unificado pendente de atualização"). O relatório unificado é um documento separado e nunca sobrescreve relatórios originais. Ao final, é obrigatório chamar complete_finding_case_review enviando para cada finding_id avaliado o verdict (apenas independent ou merged), reason e root_cause_evidence, além do resumo final. Em root_cause_evidence, detalhe as verificações idênticas/distintas e as fontes de evidência. Só declare conclusão após aprovação do servidor. Processe apenas o escopo atual sem adicionar registros externos. Em caso de ferramenta indisponível ou falha de validação, relate o fato com transparência em vez de declarar conclusão apenas em texto.`
