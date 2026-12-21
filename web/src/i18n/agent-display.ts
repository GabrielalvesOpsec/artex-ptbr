import { ptBRMessages } from "./pt-br-messages";
import catalog from "./screen-catalog.json";
import type { UITranslate } from "./use-ui-translation";

function normalizeForMatch(value: string): string {
  return value
    .trim()
    .normalize("NFD")
    .replace(/[\u0300-\u036f]/g, "")
    .replace(/\s+/g, " ")
    .toLowerCase();
}

// These are shipped names, not arbitrary Agent names or prompt content. Match
// both the reserved key and the original value so user edits remain untouched.
const shippedNames: Record<string, readonly string[]> = {
  goals: ["目标拆解", "目标拆解器", "Goal decomposition", "Decomposição de objetivos", "Quebra de objetivo"],
  planner: ["规划", "规划者", "Planner", "Planejador"],
  mainagent: ["主", "主 Agent", "Main Agent", "Agente principal"],
  worker: ["执行", "Work Agent", "Worker"],
  auto: ["Auto"],
  asset_mapper: ["资产梳理", "Asset mapper", "Mapeamento de ativos", "Mapeador de ativos"],
  pentest: ["渗透测试", "Pentest", "Teste de intrusão"],
  retester: ["漏洞复测", "Finding retest", "Reteste de vulnerabilidade", "Reteste de achado", "Achado novo teste"],
};

const normalizedShippedNames: Record<string, Set<string>> = Object.fromEntries(
  Object.entries(shippedNames).map(([key, names]) => [key, new Set(names.map(normalizeForMatch))]),
);

export function agentDisplayName(agent: { key: string; name: string }, ui: (key: string) => string): string {
  const known = normalizedShippedNames[agent.key];
  return known?.has(normalizeForMatch(agent.name)) ? ui(`builtinAgent.${agent.key}.name`) : agent.name;
}

const shippedDescriptions = new Map<string, string>();
for (const [key, pair] of Object.entries(catalog)) {
  if (!key.startsWith("builtinAgentDescription.")) continue;
  shippedDescriptions.set(normalizeForMatch(pair[0]), key);
  shippedDescriptions.set(normalizeForMatch(pair[1]), key);
  const pt = (ptBRMessages as Record<string, string>)[key];
  if (pt) shippedDescriptions.set(normalizeForMatch(pt), key);
}

export function agentDisplayDescription(agent: { key: string; description?: string }, ui: UITranslate): string {
  const text = agent.description ?? "";
  const key = normalizedShippedNames[agent.key] ? shippedDescriptions.get(normalizeForMatch(text)) : undefined;
  return key ? ui(key) : text;
}
