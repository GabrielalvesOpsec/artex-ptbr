-- =============================================================================
# ARTEX (fork pt-BR) - Tradução dinâmica de agentes e MCP servers
#
# Execute contra o PostgreSQL do ARTEX (banco 'artex'):
#   sudo -u postgres psql -d artex -f db/translate-ptbr-dynamic.sql
#
# Este script traduz nomes e descrições de agentes built-in e servidores MCP
# que ainda estejam em chinês/japonês no banco de dados.
#
# IMPORTANTE: Só execute se entender o impacto. Faz backup antes.
-- =============================================================================

-- Backup das tabelas antes de alterar (opcional, recomendado)
-- CREATE TABLE agents_ptbr_backup AS SELECT * FROM agents;
-- CREATE TABLE mcp_servers_ptbr_backup AS SELECT * FROM mcp_servers;

-- =============================================================================
-- 1. Agentes built-in (tabela: agents)
-- =============================================================================

-- Atualiza agentes cujos nomes/descrições estejam em chinês/japonês.
-- Ajuste os valores conforme o que estiver no seu banco.

UPDATE agents
SET name = 'Quebra de objetivo',
    description = 'Decompoe o objetivo da tarefa em sub-tarefas executaveis pelo planejador.'
WHERE key = 'goals' AND (name LIKE '%目标%' OR description LIKE '%目标%');

UPDATE agents
SET name = 'Planejador',
    description = 'Responsavel por planejar os passos da tarefa e gerar intencoes para os workers.'
WHERE key = 'planner' AND (name LIKE '%规划%' OR description LIKE '%规划%');

UPDATE agents
SET name = 'Agente principal',
    description = 'Agente principal da tarefa. Coordenar workers, gerar descobertas e gerenciar o grafo de exploracao.'
WHERE key = 'mainagent' AND (name LIKE '%主 Agent%' OR description LIKE '%主 Agent%');

UPDATE agents
SET name = 'Worker',
    description = 'Executa acoes concretas: requisicoes HTTP, leitura de arquivos, execucao de comandos sandbox.'
WHERE key = 'worker' AND (name LIKE '%执行%' OR description LIKE '%执行%');

UPDATE agents
SET name = 'Mapeamento de ativos',
    description = 'Mapeia ativos associados a um dominio ou IP: subdominios, IPs, servicos expostos.'
WHERE key = 'asset_mapper' AND (name LIKE '%资产%' OR description LIKE '%资产%');

UPDATE agents
SET name = 'Teste de intrusao',
    description = 'Executa fluxo completo de pentest: reconhecimento, varredura, validacao de achados.'
WHERE key = 'pentest' AND (name LIKE '%渗透%' OR description LIKE '%渗透%');

UPDATE agents
SET name = 'Reteste de vulnerabilidade',
    description = 'Reexecuta testes para confirmar se uma vulnerabilidade foi corrigida.'
WHERE key = 'retester' AND (name LIKE '%复测%' OR description LIKE '%复测%');

-- =============================================================================
-- 2. Servidores MCP (tabela: mcp_servers)
-- =============================================================================

-- Exemplo: renomear servidor placeholder ScopeSentry se ainda estiver em ingles/chines
UPDATE mcp_servers
SET name = 'ScopeSentry (Asset Sync)',
    url = NULL
WHERE name = 'ScopeSentry' AND enabled = false;

-- Se houver servidores MCP com nomes em chines, atualize manualmente:
-- UPDATE mcp_servers SET name = 'Meu Servidor MCP' WHERE name = 'NOME_EM_CHINES';

-- =============================================================================
-- 3. Verificacao apos atualizacao
-- =============================================================================

SELECT key, name, description, builtin, enabled
FROM agents
WHERE builtin = true
ORDER BY key;

SELECT id, name, transport, enabled, insecure
FROM mcp_servers
ORDER BY id;
