package agent

import (
	"context"

	"github.com/Autumn-27/artex/db"
)

// FindingRecorder is injected by the host; agents never synthesize or copy
// evidence bodies themselves. Its implementation owns the atomic write.
type FindingRecorder interface {
	Record(context.Context, db.RecordFindingInput, []db.TrafficRef) (*db.RecordedFinding, error)
}

// Tool-use guidance is appended without replacing the user's editable prompt.
// It does not require capture or claim that unavailable traffic tools exist.
const findingTrafficGuidance = "\n\n**Evidências de tráfego da vulnerabilidade (opcional)**: ao reportar uma vulnerabilidade com report_finding, se houver requisições/respostas HTTP já inspecionadas que comprovem o achado, vincule os IDs reais via traffic_refs na ordem de reprodução; domínio e horário servem apenas para filtrar candidatos e não provam relação. Para vulnerabilidades não-HTTP (como TCP), sem captura ou sem correspondência exata, omita ou passe [] e mantenha saídas de comando, logs e demais evidências verificáveis em evidence, informando o motivo da ausência de vínculo. Não adivinhe IDs nem repita sondagens apenas para capturar tráfego."

func (t *ToolSet) SetFindingRecorder(r FindingRecorder)   { t.findingRecorder = r }
func (w *Worker) SetFindingRecorder(r FindingRecorder)    { w.findingRecorder = r }
func (p *Planner) SetFindingRecorder(r FindingRecorder)   { p.findingRecorder = r }
func (m *MainAgent) SetFindingRecorder(r FindingRecorder) { m.findingRecorder = r }
