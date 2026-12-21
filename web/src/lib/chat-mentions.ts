export const mentionKinds = [
  { kind: "task", label: "任务", alias: "task", english: "Task", portuguese: "Tarefa" },
  { kind: "schedule", label: "计划任务", alias: "schedule", english: "Schedule", portuguese: "Agendamento" },
  { kind: "finding", label: "漏洞", alias: "finding", english: "Finding", portuguese: "Achado" },
  { kind: "asset", label: "资产", alias: "asset", english: "Asset", portuguese: "Ativo" },
  { kind: "company", label: "企业", alias: "company", english: "Company", portuguese: "Empresa" },
  { kind: "endpoint", label: "接口", alias: "api", english: "Endpoint", portuguese: "Endpoint" },
  { kind: "ip", label: "IP", alias: "ip", english: "IP", portuguese: "IP" },
  { kind: "app", label: "应用", alias: "app", english: "Application", portuguese: "Aplicativo" },
  { kind: "root_domain", label: "域名", alias: "domain", english: "Root domain", portuguese: "Domínio raiz" },
  { kind: "subdomain", label: "子域名", alias: "subdomain", english: "Subdomain", portuguese: "Subdomínio" },
  { kind: "service", label: "服务", alias: "service", english: "Service", portuguese: "Serviço" },
] as const;

export type MentionKind = (typeof mentionKinds)[number]["kind"];
export interface ChatMention {
  kind: MentionKind;
  id: number;
  label: string;
  description: string;
}

function normalizeAlias(value: string): string {
  return value
    .normalize("NFD")
    .replace(/[\u0300-\u036f]/g, "")
    .toLowerCase();
}

const MENTION_TOKEN_KIND_MAP: Record<string, MentionKind> = {
  // Canonical / English
  task: "task",
  schedule: "schedule",
  finding: "finding",
  asset: "asset",
  company: "company",
  endpoint: "endpoint",
  api: "endpoint",
  ip: "ip",
  app: "app",
  application: "app",
  root_domain: "root_domain",
  "root domain": "root_domain",
  domain: "root_domain",
  subdomain: "subdomain",
  service: "service",
  // Legacy Chinese tokens in saved drafts and conversation history
  任务: "task",
  计划任务: "schedule",
  计划: "schedule",
  漏洞: "finding",
  资产: "asset",
  企业: "company",
  接口: "endpoint",
  应用: "app",
  根域名: "root_domain",
  域名: "root_domain",
  子域名: "subdomain",
  服务: "service",
  // Portuguese tokens (normalized: lowercase, without diacritics)
  tarefa: "task",
  agendamento: "schedule",
  achado: "finding",
  vulnerabilidade: "finding",
  ativo: "asset",
  empresa: "company",
  aplicativo: "app",
  aplicacao: "app",
  "dominio raiz": "root_domain",
  dominio: "root_domain",
  subdominio: "subdomain",
  servico: "service",
};

export function activeMention(value: string, caret: number) {
  const before = value.slice(0, caret);
  const start = before.lastIndexOf("@");
  if (start < 0 || (start > 0 && /[\w.+/-]/.test(before[start - 1]))) return null;
  const query = before.slice(start + 1);
  if (/[[\]\r\n@]/.test(query) || query.length > 220) return null;
  return { start, end: caret, query };
}

export function mentionSearch(query: string) {
  const trimmed = query.trimStart().normalize("NFC");
  const text = normalizeAlias(trimmed);
  const aliases = mentionKinds
    .flatMap((item) =>
      [
        ...new Set([
          normalizeAlias(item.label),
          normalizeAlias(item.alias),
          normalizeAlias(item.kind),
          normalizeAlias(item.english),
          normalizeAlias(item.portuguese),
        ]),
      ].map((alias) => ({
        item,
        alias,
      })),
    )
    .sort((a, b) => b.alias.length - a.alias.length);
  for (const { item, alias } of aliases) {
    if (text === alias || text.startsWith(`${alias} `) || (/[^a-z_ ]/.test(alias) && text.startsWith(alias))) {
      return { kind: item.kind, query: trimmed.slice(alias.length).trim(), categories: [] };
    }
  }
  const categories = mentionKinds.filter((item) =>
    [item.label, item.alias, item.kind, item.english, item.portuguese].some((alias) =>
      normalizeAlias(alias).startsWith(text),
    ),
  );
  return { kind: "" as const, query: query.trim(), categories };
}

export function mentionToken(item: ChatMention) {
  const label = item.label
    .replace(/[[\]]/g, (char) => (char === "[" ? "（" : "）"))
    .replace(/\s+/g, " ")
    .slice(0, 100);
  // Stored message syntax is independent of the selected display language.
  return `@[${item.kind}#${item.id} ${label}]`;
}

export function selectedMentions(value: string, translate?: (key: string) => string) {
  // Recognize English, legacy Chinese (saved drafts / history), and Portuguese tokens (accent/case-insensitive).
  const results: Array<{ token: string; label: string; start: number }> = [];
  for (const match of value.matchAll(/@\[([^#@[\]\r\n]+)#([0-9]+)(?: ([^\]\r\n]*))?\]/g)) {
    const resolvedKind = MENTION_TOKEN_KIND_MAP[normalizeAlias(match[1].trim())];
    if (!resolvedKind) continue;
    const entry = mentionKinds.find((item) => item.kind === resolvedKind);
    const label = translate ? translate(`mention.${entry?.kind ?? "asset"}`) : (entry?.label ?? match[1]);
    results.push({
      token: match[0],
      label: `${label} #${match[2]}${match[3] ? ` · ${match[3]}` : ""}`,
      start: match.index,
    });
  }
  return results;
}
