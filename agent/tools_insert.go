package agent

import (
	"context"
	"encoding/json"
	"fmt"
	"net"
	"net/url"
	"strconv"
	"strings"

	"github.com/Autumn-27/artex/db"
	actool "github.com/Autumn-27/norma/tool"
)

// assetInterceptCandidates 提取一条待插入资产输入项的 域名/IP/URL 候选串，用于资产拦截匹配。
// URL 的 host 会拆出归类，使「只带 URL」的服务/端点资产也能被 域名/IP 规则命中。
func assetInterceptCandidates(item assetInputItem) (domains, ips, urls []string) {
	add := func(dst *[]string, s string) {
		if s = strings.TrimSpace(s); s != "" {
			*dst = append(*dst, s)
		}
	}
	add(&domains, item.Domain)
	for _, d := range item.BoundDomains {
		add(&domains, d)
	}
	add(&ips, item.IP)
	add(&ips, item.ServiceIP)
	add(&urls, item.URL)
	if item.URL != "" {
		if u, err := url.Parse(item.URL); err == nil {
			if h := u.Hostname(); h != "" {
				if net.ParseIP(h) != nil {
					add(&ips, h)
				} else {
					add(&domains, h)
				}
			}
		}
	}
	return domains, ips, urls
}

// assetInputLabel 返回一条待插入资产的简短标识，用于拦截说明消息。
func assetInputLabel(item assetInputItem) string {
	typ := strings.TrimSpace(item.Type)
	var target string
	switch {
	case strings.TrimSpace(item.Domain) != "":
		target = strings.TrimSpace(item.Domain)
	case strings.TrimSpace(item.URL) != "":
		target = strings.TrimSpace(item.URL)
	case strings.TrimSpace(item.IP) != "":
		target = strings.TrimSpace(item.IP)
	case strings.TrimSpace(item.ServiceIP) != "":
		target = strings.TrimSpace(item.ServiceIP)
	default:
		target = "(desconhecido)"
	}
	if typ != "" {
		return fmt.Sprintf("[%s] %s", typ, target)
	}
	return target
}

// =====================================================================
// Unified asset insertion tools
// =====================================================================

// SetAssetStore wires the asset store and company store onto this ToolSet
// so the insert_assets, add_company_scope, and list_assets tools are active.
func (t *ToolSet) SetAssetStore(as *db.AssetStore, cs *db.CompanyStore) {
	t.as = as
	t.cs = cs
}

// assetInputItem is one element of the insert_assets "assets" array.
type assetInputItem struct {
	Type string `json:"type"` // root_domain|ip|subdomain|app|service|endpoint

	// ---- root_domain / subdomain ----
	Domain      string   `json:"domain"`
	ICP         string   `json:"icp"`
	RecordType  string   `json:"record_type"`
	RecordValue []string `json:"record_value"`

	// ---- ip ----
	IP           string           `json:"ip"`
	BoundDomains []string         `json:"bound_domains"`
	OpenPorts    []db.PortService `json:"open_ports"`

	// ---- app ----
	AppName     string `json:"app_name"`
	BundleID    string `json:"bundle_id"`
	Category    string `json:"category"`
	Description string `json:"description"`
	AppICP      string `json:"app_icp"`
	CompanyID   *int64 `json:"company_id"` // explicit company link (app only; others auto-attribute via scope)

	// ---- service (http) ----
	URL           string           `json:"url"`
	Technologies  []string         `json:"technologies"`
	StatusCode    *int             `json:"status_code"`
	ContentLength *int64           `json:"content_length"`
	PageTitle     string           `json:"page_title"`
	FaviconMMH3   string           `json:"favicon_mmh3"`
	Auth          []map[string]any `json:"auth"`
	ServiceName   string           `json:"service_name"`
	ServiceIP     string           `json:"service_ip"` // optional enrichment IP

	// ---- service (other) ----
	Port  int    `json:"port"`
	Proto string `json:"proto"`

	// ---- endpoint ----
	Method string           `json:"method"`
	Params []map[string]any `json:"params"`
}

// insertAssets is the unified insert_assets agent tool.
func (t *ToolSet) insertAssets() actool.CoreTool {
	return writeTool(
		"insert_assets",
		"Registra em lote novos ativos descobertos, podendo misturar vários tipos na mesma chamada (veja o enum de type).\n"+
			"Campos obrigatórios por tipo: root_domain -> domain; ip -> ip (IPv4/IPv6 válido, não hostname); subdomain -> domain; app -> app_name; service (HTTP) -> url; service (não-HTTP) -> service_name+port (informe ao menos ip ou domain); endpoint -> url+method. Consulte cada campo para demais detalhes.\n"+
			"auth/technologies/params são mesclados por adição (append), sem sobrescrever valores anteriores.\n"+
			"Retorno: {results:[{index,id,type}], errors:[{index,error}]}",
		obj(map[string]any{
			// task_id não é exposto ao modelo: o vínculo à tarefa é definido pelo runtime via SetTaskID.
			"assets": map[string]any{
				"type":        "array",
				"description": "Lista de ativos; cada elemento representa um registro de ativo",
				"items": obj(map[string]any{
					"type": map[string]any{
						"type":        "string",
						"enum":        []string{"root_domain", "ip", "subdomain", "app", "service", "endpoint"},
						"description": "Tipo do ativo",
					},
					// root_domain / subdomain
					"domain":      str("Domínio raiz ou subdomínio (obrigatório para root_domain/subdomain)"),
					"icp":         str("Registro ICP (opcional)"),
					"record_type": str("Tipo de registro DNS: A/AAAA/CNAME/MX etc. (opcional para subdomain)"),
					"record_value": map[string]any{
						"type":        "array",
						"items":       map[string]any{"type": "string"},
						"description": "Lista de valores DNS resolvidos (opcional para subdomain, ex.: [\"1.2.3.4\",\"2.3.4.5\"])",
					},
					// ip
					"ip": str("Endereço IPv4/IPv6 válido — não informe hostname (para hostname use type=subdomain com domain); obrigatório para ip; opcional em service/endpoint para associar ao IP"),
					"bound_domains": map[string]any{
						"type":        "array",
						"items":       map[string]any{"type": "string"},
						"description": "Lista de domínios vinculados a este IP (opcional para ip)",
					},
					"open_ports": map[string]any{
						"type":        "array",
						"description": "Lista de portas abertas (opcional para ip)",
						"items": obj(map[string]any{
							"port":    intp("Número da porta"),
							"service": str("Nome do serviço, ex.: http/ssh/mysql (opcional)"),
						}, "port"),
					},
					// app
					"app_name":    str("Nome do aplicativo (obrigatório para app)"),
					"bundle_id":   str("Bundle ID (opcional para app)"),
					"category":    str("Categoria do aplicativo (opcional)"),
					"description": str("Descrição do aplicativo (opcional)"),
					"app_icp":     str("Registro ICP do aplicativo (opcional)"),
					"company_id":  intp("ID da empresa proprietária (opcional para app; apps não têm atribuição automática por escopo; use o id retornado por add_company_scope)"),
					// service (http)
					"url":         str("URL completa incluindo esquema e porta (obrigatório para serviço HTTP; service_type é definido automaticamente como http)"),
					"status_code": intp("Código de status HTTP, ex.: 200/301/403/404 (opcional)"),
					"content_length": map[string]any{
						"type":        "integer",
						"description": "Tamanho do corpo da resposta HTTP em bytes (opcional)",
					},
					"page_title":   str("Conteúdo da tag <title> da página (opcional)"),
					"favicon_mmh3": str("Hash MMH3 do favicon (opcional)"),
					"technologies": map[string]any{
						"type":        "array",
						"items":       map[string]any{"type": "string"},
						"description": "Lista de tecnologias/fingerprints, ex.: [\"Nginx\",\"Vue\",\"Bootstrap\"] (opcional)",
					},
					"auth": map[string]any{
						"type":        "array",
						"description": "Lista de informações de autenticação descobertas (type/username/password etc.; opcional, mesclada por adição)",
						"items":       map[string]any{"type": "object"},
					},
					// service (other, non-HTTP)
					"service_name": str("Nome do serviço, ex.: ssh/mysql/redis (obrigatório para service não-HTTP)"),
					"port":         intp("Número da porta (obrigatório para service não-HTTP)"),
					// endpoint
					"method": str("Método HTTP: GET/POST/PUT/PATCH/DELETE etc. (obrigatório para endpoint)"),
					"params": map[string]any{
						"type":        "array",
						"description": "Lista de parâmetros da requisição com location(query/body/header/path)/name/value/type (opcional, mesclada por adição)",
						"items":       map[string]any{"type": "object"},
					},
				}, "type"),
			},
		}, "assets"),
		func(ctx context.Context, in json.RawMessage) (actool.Result, error) {
			if t.as == nil {
				return actool.Errorf("insert_assets desabilitado: AssetStore não inicializado"), nil
			}
			var a struct {
				Assets []assetInputItem `json:"assets"`
			}
			if err := json.Unmarshal(in, &a); err != nil {
				return actool.Errorf("invalid input: " + err.Error()), nil
			}
			// task_id 由程序权威赋值(worker: SetTaskID)，不接受模型传入——避免模型漏传/错传
			// 导致资产未归任务或归错任务。无任务上下文的调用方(auto/pentest/chat)其 t.taskID=0。
			taskID := t.taskID

			type result struct {
				Index int    `json:"index"`
				ID    int64  `json:"id"`
				Type  string `json:"type"`
			}
			type errEntry struct {
				Index int    `json:"index"`
				Error string `json:"error"`
			}

			var results []result
			var errs []errEntry

			// 资产闸门规则一次性载入；读取失败则跳过判定（不阻断插入）。
			// 拦截规则 = 全局 ∪ 任务级 block；允许规则 = 任务级 allow。
			blockRules, _ := t.as.ListAssetInterceptRules()
			var allowRules []db.AssetInterceptRule
			if t.taskID > 0 {
				if tb, ta, err := t.as.TaskInterceptRulesSplit(t.taskID); err == nil {
					blockRules = append(blockRules, tb...)
					allowRules = ta
				}
			}

			for i, item := range a.Assets {
				// 资产闸门：先拦截后允许，被拒的资产禁止插入（跳过 Upsert 及后续副作用）。
				domains, ips, urls := assetInterceptCandidates(item)
				if d := db.EvaluateAssetGate(blockRules, allowRules, domains, ips, urls); !d.Allowed {
					errs = append(errs, errEntry{
						Index: i,
						Error: fmt.Sprintf("Ativo %s %s; inserção bloqueada", assetInputLabel(item), d.Reason),
					})
					continue
				}

				typ := strings.TrimSpace(item.Type)
				var id int64
				var err error

				switch typ {
				case "root_domain":
					id, err = t.as.UpsertRootDomain(db.UpsertRootDomainReq{
						Domain: item.Domain,
						ICP:    item.ICP,
						TaskID: taskID,
					})

				case "ip":
					id, err = t.as.UpsertIP(db.UpsertIPReq{
						IP:           item.IP,
						BoundDomains: item.BoundDomains,
						OpenPorts:    item.OpenPorts,
						TaskID:       taskID,
					})

				case "subdomain":
					id, err = t.as.UpsertSubdomain(db.UpsertSubdomainReq{
						Domain:      item.Domain,
						RecordType:  item.RecordType,
						RecordValue: item.RecordValue,
						ICP:         item.ICP,
						TaskID:      taskID,
					})

				case "app":
					id, err = t.as.UpsertApp(db.UpsertAppReq{
						Name:        item.AppName,
						BundleID:    item.BundleID,
						Category:    item.Category,
						Description: item.Description,
						ICP:         item.AppICP,
						CompanyID:   item.CompanyID,
						TaskID:      taskID,
					})

				case "service":
					// distinguish HTTP vs other by presence of url
					if item.URL != "" {
						// agent may send "ip" or "service_ip" for the enrichment IP; accept both
						svcIP := item.ServiceIP
						if svcIP == "" {
							svcIP = item.IP
						}
						id, err = t.as.UpsertHTTPService(db.UpsertHTTPServiceReq{
							URL:           item.URL,
							Technologies:  item.Technologies,
							StatusCode:    item.StatusCode,
							ContentLength: item.ContentLength,
							PageTitle:     item.PageTitle,
							FaviconMMH3:   item.FaviconMMH3,
							Auth:          item.Auth,
							IP:            svcIP,
							TaskID:        taskID,
						})
					} else {
						id, err = t.as.UpsertOtherService(db.UpsertOtherServiceReq{
							Domain:      item.Domain,
							IP:          item.IP,
							Port:        item.Port,
							ServiceName: item.ServiceName,
							Auth:        item.Auth,
							TaskID:      taskID,
						})
					}

				case "endpoint":
					id, err = t.as.UpsertEndpoint(db.UpsertEndpointReq{
						URL:    item.URL,
						Method: item.Method,
						Params: item.Params,
						IP:     item.ServiceIP,
						TaskID: taskID,
					})

				default:
					errs = append(errs, errEntry{Index: i, Error: "unknown type: " + typ})
					continue
				}

				if err != nil {
					errs = append(errs, errEntry{Index: i, Error: err.Error()})
					continue
				}
				if intelligenceEnabled() && typ == "service" && taskID > 0 {
					for _, auth := range item.Auth {
						raw, _ := json.Marshal(auth)
						input := db.IntelligenceInput{Kind: "credential", Title: fmt.Sprintf("Credenciais do serviço #%d", id), Content: string(raw), Evidence: fmt.Sprintf("Reportado por insert_assets, ativo de serviço #%d, intenção de origem #%d", id, t.ownerNode), Confidence: "observed", Status: "unverified", AssetIDs: []int64{id}}
						if _, err := t.saveIntelligence(ctx, 0, input); err != nil {
							errs = append(errs, errEntry{Index: i, Error: "ativo salvo, mas falha ao salvar inteligência de credencial: " + err.Error()})
						}
					}
				}
				results = append(results, result{Index: i, ID: id, Type: typ})
				t.writes.Assets++
				t.anchorOwner(id)
				if taskID > 0 {
					var sourceNodeID *int64
					if t.ownerNode > 0 {
						nodeID := t.ownerNode
						sourceNodeID = &nodeID
					}
					summary := "Registrado pelo agente via insert_assets"
					if t.ownerNode > 0 {
						summary = fmt.Sprintf("Registrado pelo Worker da intenção #%d via insert_assets", t.ownerNode)
					}
					_ = t.as.SetTaskAssetSource(taskID, id, "agent", summary, sourceNodeID)
				}
				// 自动入测试范围(source='auto')：只对 worker 顶层显式插入的这一项，按其
				// 类型加保守范围；side-effect 派生的资产不经此处，故范围不盲目扩大。taskID=0 时无操作。
				// 与覆盖度开关无关：task_scope 是任务的范围边界(list/查询的过滤基准)，
				// 覆盖度开关只决定要不要把它当分母去算指标，不决定要不要累积范围本身。
				{
					svcIP := item.ServiceIP
					if svcIP == "" {
						svcIP = item.IP
					}
					_ = t.as.AddAutoScope(taskID, typ, item.Domain, item.URL, svcIP)
				}
			}

			return jsonResult(map[string]any{
				"results": results,
				"errors":  errs,
			})
		},
	)
}

// addCompanyScope writes to company_scope table and triggers asset attribution.
func (t *ToolSet) addCompanyScope() actool.CoreTool {
	return writeTool(
		"add_company_scope",
		"Adiciona domínios, IPs, CIDRs, registros ICP ou palavras-chave corporativas ao [escopo de ativos] de uma empresa — domínios, redes e ICPs vinculam automaticamente ativos correspondentes; palavras-chave servem apenas como dica de escopo para os agentes.\n"+
			"Nome da empresa é único: cria se não existir ou reutiliza adicionando os novos itens de escopo.\n"+
			"Informe um item por linha em scope: domínio raiz / URL / IP único / bloco CIDR / ICP / palavra-chave corporativa.\n"+
			"Informe sempre reason com a evidência de atribuição (WHOIS/certificado/ASN etc.).\n"+
			"Proteção: rejeita TLDs puros e blocos amplos demais (IPv4 exige /16-/32, IPv6 exige /32-/128); linhas inválidas são ignoradas e retornadas em errors.",
		obj(map[string]any{
			"company": str("Nome da empresa (cria se não existir, reutiliza se já existir; nome único)"),
			"scope":   str("Escopo de ativos, um por linha: domínio / URL / IP / CIDR / ICP / palavra-chave"),
			"reason":  str("Base/evidência da atribuição (preenchimento obrigatório)"),
			"logo":    str("URL do logotipo da empresa (opcional; usado apenas ao criar)"),
		}, "company", "scope"),
		func(_ context.Context, in json.RawMessage) (actool.Result, error) {
			if t.cs == nil {
				return actool.Errorf("add_company_scope desabilitado: CompanyStore não inicializado"), nil
			}
			var a struct {
				Company string `json:"company"`
				Scope   string `json:"scope"`
				Reason  string `json:"reason"`
				Logo    string `json:"logo"`
			}
			if err := json.Unmarshal(in, &a); err != nil {
				return actool.Errorf(err.Error()), nil
			}
			if strings.TrimSpace(a.Company) == "" {
				return actool.Errorf("company é obrigatório"), nil
			}
			companyID, _, err := t.cs.UpsertCompany(a.Company, a.Logo)
			if err != nil {
				return actool.Errorf("falha ao criar/obter empresa: " + err.Error()), nil
			}
			lines := splitLines(a.Scope)
			added, skipped, invalid, errMsgs := t.cs.AddScope(companyID, lines, a.Reason)
			out := map[string]any{
				"company_id": companyID,
				"added":      added,
				"skipped":    skipped,
				"invalid":    invalid,
			}
			if len(errMsgs) > 0 {
				out["errors"] = errMsgs
			}
			return jsonResult(out)
		},
	)
}

// addTaskScope lets the plan agent add test scope to THE CURRENT TASK — the coverage
// denominator and the task's authorization edge. Worker discoveries are auto-scoped
// (precise host) by insertAssets; this tool is for DELIBERATELY WIDENING: pull a whole
// root domain or whole company into scope, or add a specific subdomain / ip.
func (t *ToolSet) addTaskScope() actool.CoreTool {
	return writeTool(
		"add_task_scope",
		"Adiciona escopo de teste à [tarefa atual] — define a fronteira autorizada e o denominador da cobertura de ativos.\n"+
			"Valores de kind: company (ativos da empresa) / root_domain (domínio raiz e subdomínios) / subdomain (subdomínio exato) / ip / cidr / icp / keyword.\n"+
			"Nota: hosts descobertos pelos workers entram automaticamente com escopo preciso; use esta ferramenta para ampliar deliberadamente o escopo (domínio raiz/empresa) ou adicionar subdomínio/IP específico.\n"+
			"value: nome ou ID da empresa (para company); domínio (root_domain/subdomain); IP ou bloco (ip/cidr); registro ou palavra-chave (icp/keyword).\n"+
			"Informe sempre reason para auditoria. Para múltiplos itens, use o array entries.",
		obj(map[string]any{
			"entries": map[string]any{"type": "array", "description": "Em lote: [{kind, value}], onde kind ∈ company/root_domain/subdomain/ip/cidr/icp/keyword.", "items": map[string]any{"type": "object"}},
			"kind":    str("[item único] company / root_domain / subdomain / ip / cidr / icp / keyword"),
			"value":   str("[item único] nome ou ID da empresa / domínio / IP / CIDR / ICP / palavra-chave"),
			"reason":  str("Justificativa da inclusão (para auditoria; preenchimento obrigatório)"),
		}),
		func(_ context.Context, in json.RawMessage) (actool.Result, error) {
			if t.as == nil {
				return actool.Errorf("add_task_scope desabilitado: AssetStore não inicializado"), nil
			}
			if t.taskID <= 0 {
				return actool.Errorf("add_task_scope exige contexto de tarefa ativo"), nil
			}
			type scopeEntry struct {
				Kind  string `json:"kind"`
				Value string `json:"value"`
			}
			var a struct {
				Entries    []scopeEntry `json:"entries"`
				scopeEntry              // 单条模式
				Reason     string       `json:"reason"`
			}
			_ = json.Unmarshal(in, &a)
			items := a.Entries
			if len(items) == 0 {
				items = []scopeEntry{a.scopeEntry}
			}
			var added []map[string]any
			errs := map[string]string{}
			for i, e := range items {
				ts, err := t.as.AddAgentScope(t.taskID, strings.TrimSpace(e.Kind), e.Value, a.Reason, "agent")
				if err != nil {
					errs[strconv.Itoa(i)] = err.Error()
					continue
				}
				added = append(added, map[string]any{"kind": ts.Kind, "domain": ts.Domain, "net": ts.Net, "value": ts.Value, "company_id": ts.CompanyID})
			}
			out := map[string]any{"added": added}
			if len(errs) > 0 {
				out["errors"] = errs
			}
			return jsonResult(out)
		},
	)
}

// listUntestedAssets lets the plan agent pull the current + directly inherited
// scope's not-yet-tested assets on demand (filter by type, paginated).
func (t *ToolSet) listUntestedAssets() actool.CoreTool {
	return readTool(
		"list_untested_assets",
		"Consulta ativos no escopo da [tarefa atual e tarefas relacionadas diretas] ainda sem âncora de fato (escopos relacionados são somente leitura; use para decidir se vale complementar testes).\n"+
			"Filtro opcional por tipo: root_domain/subdomain/service/app/endpoint/ip.\n"+
			"Paginação: page começa em 1, page_size padrão 10. Retorna {assets:[{id,type,label}], total, page, page_size}. Disponível apenas em contexto de tarefa.",
		obj(map[string]any{
			"type":      str("Filtro de tipo de ativo (opcional): root_domain/subdomain/service/app/endpoint/ip"),
			"page":      intp("Número da página, iniciando em 1 (padrão 1)"),
			"page_size": intp("Itens por página (padrão 10)"),
		}),
		func(_ context.Context, in json.RawMessage) (actool.Result, error) {
			if t.as == nil {
				return actool.Errorf("list_untested_assets desabilitado: AssetStore não inicializado"), nil
			}
			if t.taskID <= 0 || t.ts == nil {
				return actool.Errorf("list_untested_assets exige contexto de tarefa"), nil
			}
			var a struct {
				Type     string `json:"type"`
				Page     int    `json:"page"`
				PageSize int    `json:"page_size"`
			}
			_ = json.Unmarshal(in, &a)
			if a.Page <= 0 {
				a.Page = 1
			}
			if a.PageSize <= 0 {
				a.PageSize = 10
			}
			offset := (a.Page - 1) * a.PageSize
			assets, total, err := t.as.ListUntestedAssetsWithSources(t.taskID, strings.TrimSpace(a.Type), a.PageSize, offset)
			if err != nil {
				return actool.Errorf(err.Error()), nil
			}
			return jsonResult(map[string]any{
				"assets": assets, "total": total, "page": a.Page, "page_size": a.PageSize,
			})
		},
	)
}

// listAssets lets an agent query the asset table.
func (t *ToolSet) listAssets() actool.CoreTool {
	return readTool(
		"list_assets",
		"Consulta o repositório de ativos por expressão DSL ou diretamente por id/ids, com paginação. Por padrão retorna apenas ativos da tarefa atual e tarefas relacionadas diretas; quando o usuário ativa 'Compartilhar ativos globais', consulta todo o repositório.\n"+
			"DSL: field=value busca parcial (ILIKE) | field==value exata | field!=value exclusão | campos numéricos aceitam > >= < <= | termo solto = busca textual ampla; combine com AND/OR (AND tem precedência) e parênteses. Passe o tipo de ativo no parâmetro separado type.\n"+
			"Sem id/ids, dsl não pode ser vazio (consultas irrestritas de toda a base não são permitidas).\n"+
			"Campos disponíveis: domain, root_domain, ip, url, page_title, icp, service_name, app_name, method (ex.: GET/POST), service_type (http|other), record_type (ex.: A/CNAME), technology (array, = parcial == exato), port/status_code/company_id (inteiros).\n"+
			"Exemplos: status_code>=400 AND technology=shiro ; (port==80 OR port==443) AND technology=nginx",
		obj(map[string]any{
			"dsl":    str(`Expressão de busca DSL (veja sintaxe/campos na descrição da ferramenta). Obrigatória quando id/ids não forem informados.`),
			"type":   str("Filtro de tipo de ativo: root_domain|ip|subdomain|app|service|endpoint (campo separado combinável com dsl; apenas type não basta sem dsl)"),
			"id":     intp("Busca direta por um único ID de ativo (opcional, mutuamente exclusivo com dsl/type)"),
			"ids":    map[string]any{"type": "array", "items": map[string]any{"type": "integer"}, "description": "Busca direta por múltiplos IDs de ativo (opcional, mutuamente exclusivo com dsl/type)"},
			"limit":  intp("Limite de retorno, padrão 10 (opcional)"),
			"offset": intp("Deslocamento de paginação, padrão 0 (opcional)"),
		}),
		func(_ context.Context, in json.RawMessage) (actool.Result, error) {
			if t.as == nil {
				return actool.Errorf("list_assets desabilitado: AssetStore não inicializado"), nil
			}
			var a struct {
				DSL    string  `json:"dsl"`
				Type   string  `json:"type"`
				ID     int64   `json:"id"`
				IDs    []int64 `json:"ids"`
				Limit  int     `json:"limit"`
				Offset int     `json:"offset"`
			}
			_ = json.Unmarshal(in, &a)
			if a.Limit <= 0 {
				a.Limit = 10
			}

			var assets []*db.Asset
			var err error
			switch {
			case a.ID > 0:
				assets, err = t.as.GetByIDsInScope(t.taskID, []int64{a.ID})
			case len(a.IDs) > 0:
				assets, err = t.as.GetByIDsInScope(t.taskID, a.IDs)
			case a.DSL != "":
				assets, err = t.as.QueryDSLInScope(a.DSL, a.Type, t.taskID, a.Limit, a.Offset)
			default:
				return actool.Errorf("dsl não pode ser vazio quando id/ids não são informados: informe uma condição de consulta"), nil
			}
			if err != nil {
				return actool.Errorf("Erro de DSL: " + err.Error()), nil
			}
			return jsonResult(map[string]any{
				"count":  len(assets),
				"assets": assets,
			})
		},
	)
}

// listCompanies lets an agent enumerate companies (企业) with their scope + asset count.
func (t *ToolSet) listCompanies() actool.CoreTool {
	return readTool(
		"list_companies",
		"Lista as [empresas/organizações] visíveis na tarefa atual com seus escopos (scope) e contagem de ativos; com compartilhamento global ativo, lista empresas globais. "+
			"Útil para obter company_id (para vincular apps em insert_assets ou filtrar em list_assets). "+
			"O parâmetro opcional search filtra pelo nome (sem diferenciar maiúsculas/minúsculas); vazio retorna todas.",
		obj(map[string]any{
			"search": str("Filtro parcial por nome da empresa (opcional, case-insensitive); vazio retorna todas"),
		}),
		func(_ context.Context, in json.RawMessage) (actool.Result, error) {
			if t.cs == nil {
				return actool.Errorf("list_companies desabilitado: CompanyStore não inicializado"), nil
			}
			var a struct {
				Search string `json:"search"`
			}
			_ = json.Unmarshal(in, &a)
			cos, err := t.cs.ListCompaniesForTask(t.taskID)
			if err != nil {
				return actool.Errorf("falha ao consultar empresas: " + err.Error()), nil
			}
			q := strings.ToLower(strings.TrimSpace(a.Search))
			type companyOut struct {
				ID         int64    `json:"id"`
				Name       string   `json:"name"`
				AssetCount int      `json:"asset_count"`
				Scope      []string `json:"scope"`
			}
			out := make([]companyOut, 0, len(cos))
			for _, c := range cos {
				if q != "" && !strings.Contains(strings.ToLower(c.Name), q) {
					continue
				}
				scope := make([]string, 0, len(c.Scope))
				for _, r := range c.Scope {
					scope = append(scope, r.Raw)
				}
				out = append(out, companyOut{ID: c.ID, Name: c.Name, AssetCount: c.AssetCount, Scope: scope})
			}
			return jsonResult(map[string]any{"count": len(out), "companies": out})
		},
	)
}

// splitLines splits a multi-line string into non-empty trimmed lines.
func splitLines(s string) []string {
	var out []string
	for _, line := range strings.Split(s, "\n") {
		line = strings.TrimSpace(line)
		if line != "" {
			out = append(out, line)
		}
	}
	return out
}

// WorkerTools returns the tool set for a work agent.
func (t *ToolSet) WorkerTools() []actool.CoreTool {
	return []actool.CoreTool{
		// list_findings 保留：报漏洞前先查本任务已确认漏洞，避免重复上报同一漏洞。
		t.listFindings(),
		t.addFinding(), t.recordFact(), t.recordIntelligence(),
		// asset management (handlers guard nil store internally)。
		// add_company_scope 不给 worker：定义企业资产范围属规划/主控/Auto 的职责，worker 只执行探索。
		t.insertAssets(), t.listAssets(),
		// 跨 work 回看：worker 也可复用其他 work 的观察，避免重复劳动。
		// search_all_worker_traces：不必先知道 intent_id，按关键字全局捞命中步骤；
		// get_worker_trace：锁定某条 work 后列步骤/就地搜/取完整内容。
		t.searchAllWorkerTraces(), t.getWorkerTrace(),
		// node_detail：worker 拿到 intent_id/节点 id 后可查该节点完整详情（配合上面的回看）。
		t.nodeDetail(),
		// 以下工具仍【不给】worker，只留给 planner/main（读上下文、跨 work 复盘是规划职责，
		// worker 只做单条意图的执行与写回）：list_facts / list_companies / list_worker_traces。
	}
}

// MainAgentTools returns the human-interface tool set.
func (t *ToolSet) MainAgentTools() []actool.CoreTool {
	return []actool.CoreTool{
		t.graphOverview(), t.listFindings(), t.listFacts(), t.nodeDetail(),
		t.expandDigest(), // cold-digest §6.1
		t.getWorkerOutput(), t.getWorkerTrace(), t.searchAllWorkerTraces(), t.addHint(), t.addIntent(),
		// steer_work：人可对某条正在运行的意图(work)实时注入纠偏指令（不打断、不丢进展）。
		t.steerWorkTool(),
		// set_goals：人可在运行时给本任务补一个新的最终目标（规划者据此重判是否达成）。
		t.setGoals(),
		// set_constraints：人可在运行时给本任务补/改操作约束（allow/deny），约束 planner/worker 的探索边界。
		t.setConstraints(),
		// asset management (handlers guard nil store internally)
		t.insertAssets(), t.addCompanyScope(), t.listAssets(),
		t.addFinding(), t.recordFact(), t.recordIntelligence(),
		t.addTaskScope(),
		// list_untested_assets：按需查本任务范围内未测资产(类型+分页)，自行决定补测。
		t.listUntestedAssets(),
	}
}

// AllDomainTools returns the union of all domain tools across all agent types,
// deduped by name (mainagent order wins). Used by the server to build a registry
// for injecting domain tools into agents (Auto, custom) that don't own a per-task
// ToolSet. The caller provides real stores; tools are callable at taskID=0 scope.
func (t *ToolSet) AllDomainTools() []actool.CoreTool {
	seen := map[string]bool{}
	var out []actool.CoreTool
	all := append(append(t.MainAgentTools(), t.PlannerTools()...), t.WorkerTools()...)
	for _, tool := range all {
		if !seen[tool.Name()] {
			seen[tool.Name()] = true
			out = append(out, tool)
		}
	}
	return out
}
