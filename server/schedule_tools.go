package server

import (
	"context"
	"encoding/json"
	"fmt"
	"log"
	"strconv"
	"strings"
	"time"
	actool "github.com/Autumn-27/norma/tool"
)

func parseInt64Flexible(raw json.RawMessage) (int64, bool) {
	if len(raw) == 0 {
		return 0, false
	}
	var n int64
	if json.Unmarshal(raw, &n) == nil && n > 0 {
		return n, true
	}
	var s string
	if json.Unmarshal(raw, &s) == nil {
		s = strings.TrimSpace(strings.TrimPrefix(strings.TrimSpace(s), "#"))
		if v, err := strconv.ParseInt(s, 10, 64); err == nil && v > 0 {
			return v, true
		}
	}
	return 0, false
}

func parseInt64SliceFlexible(raws []json.RawMessage) ([]int64, error) {
	out := make([]int64, 0, len(raws))
	seen := map[int64]bool{}
	for _, r := range raws {
		id, ok := parseInt64Flexible(r)
		if !ok {
			return nil, fmt.Errorf("ID de tarefa inválido: %s", string(r))
		}
		if !seen[id] {
			seen[id] = true
			out = append(out, id)
		}
	}
	return out, nil
}

func serverClockMeta(now time.Time) (string, string, int) {
	_, offsetSec := now.Zone()
	return now.Format(time.RFC3339), time.Local.String(), offsetSec / 60
}

func (s *Server) toolListTaskSchedules() actool.CoreTool {
	return roTool("list_task_schedules",
		"Consulta todos os agendamentos de calendário de tarefas (incluindo horário e fuso horário atuais do servidor, tipo de regra, janelas de início/término, tarefas associadas, configuração de proxy, status e próximo disparo).",
		objSchema(map[string]any{}),
		func(context.Context, json.RawMessage) (actool.Result, error) {
			if s.m.pg == nil {
				return actool.Errorf("banco de dados não inicializado"), nil
			}
			items, err := s.m.pg.ListTaskSchedules()
			if err != nil {
				return actool.Errorf("falha ao consultar agendamentos: " + err.Error()), nil
			}
			dtos := make([]map[string]any, 0, len(items))
			for _, item := range items {
				dtos = append(dtos, s.scheduleDTO(item))
			}
			srvTime, srvTZ, srvOffset := serverClockMeta(time.Now())
			return jsonResult(map[string]any{
				"server_time":               srvTime,
				"server_timezone":           srvTZ,
				"server_utc_offset_minutes": srvOffset,
				"schedules":                 dtos,
			})
		})
}

func (s *Server) toolCreateTaskSchedule() actool.CoreTool {
	return wrTool("create_task_schedule",
		"Cria um agendamento de calendário para controlar automaticamente a execução e a pausa de uma ou mais tarefas em janelas de horário definidas (com vinculação opcional de proxy de saída/pool de proxies).\n"+
			"- schedule_type=weekly: repetição semanal; informe weekdays de 1 a 7 (1=segunda…7=domingo), start_time obrigatório (HH:MM), end_time opcional (vazio = execução contínua após iniciar; anterior a start_time = atravessa a meia-noite até o dia seguinte).\n"+
			"- schedule_type=once: execução única ou intervalo de vários dias; run_date obrigatório (YYYY-MM-DD), end_date opcional (YYYY-MM-DD), start_time obrigatório, end_time opcional.\n"+
			"- Antes de criar, você pode usar list_task_schedules para consultar o server_time atual ou list_tasks para obter os IDs das tarefas.",
		objSchema(map[string]any{
			"name":              strParam("Nome do agendamento (obrigatório)"),
			"schedule_type":     map[string]any{"type": "string", "enum": []string{"once", "weekly"}, "description": "Tipo de regra: once=única, weekly=semanal"},
			"start_time":        strParam("Horário de início no formato HH:MM (ex.: 18:00)"),
			"end_time":          strParam("Horário de término no formato HH:MM (opcional; vazio=execução contínua; menor que start_time=termina no dia seguinte)"),
			"run_date":          strParam("Data de início YYYY-MM-DD (obrigatória quando schedule_type=once)"),
			"end_date":          strParam("Data de término YYYY-MM-DD (opcional; usada apenas em schedule_type=once de vários dias)"),
			"weekdays":          map[string]any{"type": "array", "items": map[string]any{"type": "integer"}, "description": "Lista de dias da semana 1-7 para repetição semanal (1=segunda…7=domingo; obrigatória quando schedule_type=weekly)"},
			"timezone_mode":     map[string]any{"type": "string", "enum": []string{"beijing", "system"}, "description": "Modo de fuso horário: beijing=horário de Pequim (padrão), system=fuso horário atual do servidor"},
			"enabled":           map[string]any{"type": "boolean", "description": "Se está habilitado (padrão: true)"},
			"start_immediately": map[string]any{"type": "boolean", "description": "Se deve iniciar imediatamente as tarefas associadas ao salvar (padrão: false)"},
			"task_ids":          map[string]any{"type": "array", "items": map[string]any{"type": "string"}, "description": "Lista de IDs das tarefas associadas (aceita números ou strings)"},
			"proxy_mode":        map[string]any{"type": "string", "enum": []string{"inherit", "direct", "pool", "proxy"}, "description": "Opcional: modo de proxy aplicado às tarefas associadas quando o agendamento disparar"},
			"proxy_pool_id":     strParam("Opcional (com proxy_mode=proxy): ID ou nome do nó do pool de proxies"),
			"proxy_url":         strParam("Opcional (com proxy_mode=proxy e sem proxy_pool_id): URL de proxy personalizada"),
		}, "name", "schedule_type", "start_time"),
		func(_ context.Context, in json.RawMessage) (actool.Result, error) {
			if s.m.pg == nil {
				return actool.Errorf("banco de dados não inicializado"), nil
			}
			var a struct {
				Name             string            `json:"name"`
				Enabled          *bool             `json:"enabled"`
				TimezoneMode     string            `json:"timezone_mode"`
				ScheduleType     string            `json:"schedule_type"`
				RunDate          string            `json:"run_date"`
				EndDate          string            `json:"end_date"`
				Weekdays         []int             `json:"weekdays"`
				StartTime        string            `json:"start_time"`
				EndTime          string            `json:"end_time"`
				StartImmediately bool              `json:"start_immediately"`
				TaskIDs          []json.RawMessage `json:"task_ids"`
				ProxyMode        string            `json:"proxy_mode"`
				ProxyPoolID      string            `json:"proxy_pool_id"`
				ProxyURL         string            `json:"proxy_url"`
			}
			if err := json.Unmarshal(in, &a); err != nil {
				return actool.Errorf("parâmetros inválidos: " + err.Error()), nil
			}
			taskIDs, err := parseInt64SliceFlexible(a.TaskIDs)
			if err != nil {
				return actool.Errorf(err.Error()), nil
			}
			enabled := true
			if a.Enabled != nil {
				enabled = *a.Enabled
			}
			req := scheduleRequest{
				Name:             a.Name,
				Enabled:          &enabled,
				TimezoneMode:     a.TimezoneMode,
				ScheduleType:     a.ScheduleType,
				RunDate:          a.RunDate,
				EndDate:          a.EndDate,
				Weekdays:         a.Weekdays,
				StartTime:        a.StartTime,
				EndTime:          a.EndTime,
				StartImmediately: a.StartImmediately,
				ProxyMode:        a.ProxyMode,
				ProxyPoolID:      a.ProxyPoolID,
				ProxyURL:         a.ProxyURL,
				TaskIDs:          taskIDs,
			}
			input := s.scheduleInput(req, nil)
			if err := s.validateScheduleProxy(&input, nil); err != nil {
				return actool.Errorf("configuração de proxy inválida: " + err.Error()), nil
			}
			item, err := s.m.pg.CreateTaskSchedule(input)
			if err != nil {
				return actool.Errorf("falha ao criar agendamento: " + err.Error()), nil
			}
			s.applyScheduleProxyToTasks(item)
			if req.StartImmediately && item.Enabled {
				s.runScheduleTasks(item)
			}
			return jsonResult(s.scheduleDTO(item))
		})
}

func (s *Server) toolUpdateTaskSchedule() actool.CoreTool {
	return wrTool("update_task_schedule",
		"Altera um agendamento de calendário existente (envie apenas os campos que deseja mudar; os demais mantêm o valor atual). Permite editar janelas de horário, dias da semana, tarefas associadas, status ou proxy/pool de proxies.",
		objSchema(map[string]any{
			"schedule_id":       strParam("ID do agendamento a alterar (obrigatório)"),
			"name":              strParam("Opcional: novo nome"),
			"enabled":           map[string]any{"type": "boolean", "description": "Opcional: habilitar ou pausar o agendamento"},
			"schedule_type":     map[string]any{"type": "string", "enum": []string{"once", "weekly"}, "description": "Opcional: tipo de regra"},
			"timezone_mode":     map[string]any{"type": "string", "enum": []string{"beijing", "system"}, "description": "Opcional: modo de fuso horário"},
			"run_date":          strParam("Opcional: data de início YYYY-MM-DD"),
			"end_date":          strParam("Opcional: data de término YYYY-MM-DD (envie string vazia para limpar)"),
			"weekdays":          map[string]any{"type": "array", "items": map[string]any{"type": "integer"}, "description": "Opcional: lista de dias da semana 1-7"},
			"start_time":        strParam("Opcional: horário de início HH:MM"),
			"end_time":          strParam("Opcional: horário de término HH:MM (envie string vazia para execução contínua)"),
			"start_immediately": map[string]any{"type": "boolean", "description": "Opcional: iniciar imediatamente"},
			"task_ids":          map[string]any{"type": "array", "items": map[string]any{"type": "string"}, "description": "Opcional: substituir lista de IDs das tarefas associadas"},
			"proxy_mode":        map[string]any{"type": "string", "enum": []string{"inherit", "direct", "pool", "proxy"}, "description": "Opcional: modo de proxy"},
			"proxy_pool_id":     strParam("Opcional: ID ou nome do nó do pool de proxies"),
			"proxy_url":         strParam("Opcional: URL de proxy personalizada"),
		}, "schedule_id"),
		func(_ context.Context, in json.RawMessage) (actool.Result, error) {
			if s.m.pg == nil {
				return actool.Errorf("banco de dados não inicializado"), nil
			}
			var a struct {
				ScheduleID       json.RawMessage   `json:"schedule_id"`
				Name             *string           `json:"name"`
				Enabled          *bool             `json:"enabled"`
				TimezoneMode     *string           `json:"timezone_mode"`
				ScheduleType     *string           `json:"schedule_type"`
				RunDate          *string           `json:"run_date"`
				EndDate          *string           `json:"end_date"`
				Weekdays         *[]int            `json:"weekdays"`
				StartTime        *string           `json:"start_time"`
				EndTime          *string           `json:"end_time"`
				StartImmediately *bool             `json:"start_immediately"`
				TaskIDs          *[]json.RawMessage `json:"task_ids"`
				ProxyMode        *string           `json:"proxy_mode"`
				ProxyPoolID      *string           `json:"proxy_pool_id"`
				ProxyURL         *string           `json:"proxy_url"`
			}
			if err := json.Unmarshal(in, &a); err != nil {
				return actool.Errorf("parâmetros inválidos: " + err.Error()), nil
			}
			id, ok := parseInt64Flexible(a.ScheduleID)
			if !ok {
				return actool.Errorf("schedule_id inválido"), nil
			}
			old, err := s.m.pg.GetTaskSchedule(id)
			if err != nil {
				return actool.Errorf(fmt.Sprintf("agendamento #%d não encontrado", id)), nil
			}
			trimClock := func(v string) string {
				if len(v) >= 5 {
					return v[:5]
				}
				return v
			}
			req := scheduleRequest{
				Name:             old.Name,
				Enabled:          &old.Enabled,
				TimezoneMode:     old.TimezoneMode,
				ScheduleType:     old.ScheduleType,
				RunDate:          old.RunDate,
				EndDate:          old.EndDate,
				Weekdays:         old.Weekdays,
				StartTime:        trimClock(old.StartTime),
				EndTime:          trimClock(old.EndTime),
				StartImmediately: old.StartImmediately,
				ProxyMode:        old.ProxyMode,
				ProxyPoolID:      old.ProxyPoolID,
				ProxyURL:         old.ProxyURL,
				TaskIDs:          old.TaskIDs,
			}
			if a.Name != nil {
				req.Name = *a.Name
			}
			if a.Enabled != nil {
				req.Enabled = a.Enabled
			}
			if a.TimezoneMode != nil {
				req.TimezoneMode = *a.TimezoneMode
			}
			if a.ScheduleType != nil {
				req.ScheduleType = *a.ScheduleType
			}
			if a.RunDate != nil {
				req.RunDate = *a.RunDate
			}
			if a.EndDate != nil {
				req.EndDate = *a.EndDate
			}
			if a.Weekdays != nil {
				req.Weekdays = *a.Weekdays
			}
			if a.StartTime != nil {
				req.StartTime = *a.StartTime
			}
			if a.EndTime != nil {
				req.EndTime = *a.EndTime
			}
			if a.StartImmediately != nil {
				req.StartImmediately = *a.StartImmediately
			}
			if a.TaskIDs != nil {
				ids, perr := parseInt64SliceFlexible(*a.TaskIDs)
				if perr != nil {
					return actool.Errorf(perr.Error()), nil
				}
				req.TaskIDs = ids
			}
			if a.ProxyMode != nil {
				req.ProxyMode = *a.ProxyMode
			}
			if a.ProxyPoolID != nil {
				req.ProxyPoolID = *a.ProxyPoolID
			}
			if a.ProxyURL != nil {
				req.ProxyURL = *a.ProxyURL
			}

			input := s.scheduleInput(req, old)
			if err := s.validateScheduleProxy(&input, old); err != nil {
				return actool.Errorf("configuração de proxy inválida: " + err.Error()), nil
			}
			item, err := s.m.pg.UpdateTaskSchedule(id, input)
			if err != nil {
				return actool.Errorf("falha ao atualizar agendamento: " + err.Error()), nil
			}
			s.applyScheduleProxyToTasks(item)
			return jsonResult(s.scheduleDTO(item))
		})
}

func (s *Server) toolDeleteTaskSchedule() actool.CoreTool {
	return wrTool("delete_task_schedule",
		"Exclui o agendamento de calendário especificado (sem excluir as tarefas associadas a ele).",
		objSchema(map[string]any{
			"schedule_id": strParam("ID do agendamento a excluir (obrigatório)"),
		}, "schedule_id"),
		func(_ context.Context, in json.RawMessage) (actool.Result, error) {
			if s.m.pg == nil {
				return actool.Errorf("banco de dados não inicializado"), nil
			}
			var a struct {
				ScheduleID json.RawMessage `json:"schedule_id"`
			}
			if err := json.Unmarshal(in, &a); err != nil {
				return actool.Errorf("parâmetros inválidos: " + err.Error()), nil
			}
			id, ok := parseInt64Flexible(a.ScheduleID)
			if !ok {
				return actool.Errorf("schedule_id inválido"), nil
			}
			if _, err := s.m.pg.GetTaskSchedule(id); err != nil {
				return actool.Errorf(fmt.Sprintf("agendamento #%d não encontrado", id)), nil
			}
			if err := s.m.pg.DeleteTaskSchedule(id); err != nil {
				return actool.Errorf("falha ao excluir agendamento: " + err.Error()), nil
			}
			return jsonResult(map[string]any{"deleted": true, "schedule_id": id})
		})
}

// seedScheduleToolBindings binds calendar schedule tools to chat agents ONCE
// on existing DBs so users can create/manage calendar schedules from chat.
func (s *Server) seedScheduleToolBindings() {
	const flag = "schedule_tool_bindings_v1"
	if v, _, _ := s.m.pg.GetSetting(flag); v == "true" {
		return
	}
	keys := []string{"list_task_schedules", "create_task_schedule", "update_task_schedule", "delete_task_schedule"}
	for _, agentKey := range []string{"auto", "mainagent", "pentest"} {
		if err := s.m.pg.AddAgentToToolBinding(agentKey, keys); err != nil {
			log.Printf("[%s] falha ao vincular ferramentas padrão de agendamento: %v", agentKey, err)
			return
		}
	}
	_ = s.m.pg.SetSetting(flag, "true")
}
