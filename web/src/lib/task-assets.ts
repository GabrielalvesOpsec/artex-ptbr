import type { UITranslate } from "@/i18n/use-ui-translation";
import type { NewAssetType } from "@/lib/types";

const ASSET_TYPE_LABELS: Record<NewAssetType, { fallback: string; key: string }> = {
  app: { fallback: "Aplicativo", key: "screen.63c73c4730f447" },
  endpoint: { fallback: "Endpoint", key: "screen.c80d519245a7e8" },
  ip: { fallback: "IP", key: "" },
  root_domain: { fallback: "Domínio raiz", key: "screen.bc208f697acff9" },
  service: { fallback: "Serviço", key: "screen.ec309ab207ef7f" },
  subdomain: { fallback: "Subdomínio", key: "screen.4b4788120c34db" },
};

const TASK_ASSET_SOURCE_LABELS: Record<string, { fallback: string; key: string }> = {
  agent: { fallback: "Descoberto por agente", key: "screen.680a339a5c98f7" },
  anchor: { fallback: "Âncora do quadro", key: "screen.d65da55a0a1791" },
  api: { fallback: "API de ativos", key: "screen.99f4bdf8ae9c1b" },
  company: { fallback: "Vínculo empresarial", key: "screen.7d5dc0e0a21a6a" },
  legacy: { fallback: "Vínculo histórico", key: "screen.2107d984e7746f" },
  manual: { fallback: "Adicionado manualmente", key: "screen.fb4661d852fe90" },
  system: { fallback: "Vínculo do sistema", key: "screen.1078f37cfb23c7" },
  task: { fallback: "Inicialização de tarefa", key: "screen.94ef1924a51e2f" },
};

export function taskAssetTypeLabel(type: NewAssetType, ui?: UITranslate): string {
  const entry = ASSET_TYPE_LABELS[type];
  if (!entry) return type;
  return ui && entry.key ? ui(entry.key) : entry.fallback;
}

export function taskAssetSourceLabel(source: string, ui?: UITranslate): string {
  const entry = TASK_ASSET_SOURCE_LABELS[source];
  if (!entry) return source;
  return ui ? ui(entry.key) : entry.fallback;
}
