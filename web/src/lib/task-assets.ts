import { translateFixedUIText } from "@/i18n/fixed-ui-text";
import type { UITranslate } from "@/i18n/use-ui-translation";
import type { NewAssetType } from "@/lib/types";

const ASSET_TYPE_LABELS: Record<NewAssetType, string> = {
  app: "Aplicativo",
  endpoint: "Endpoint",
  ip: "IP",
  root_domain: "Domínio raiz",
  service: "Serviço",
  subdomain: "Subdomínio",
};

const TASK_ASSET_SOURCE_LABELS: Record<string, string> = {
  agent: "Descoberto por Agente",
  anchor: "Âncora do quadro negro",
  api: "Ativo via API",
  company: "Vinculado à empresa",
  legacy: "Vinculação histórica",
  manual: "Adicionado manualmente",
  system: "Vinculação do sistema",
  task: "Inicialização de tarefa",
};

export function taskAssetTypeLabel(type: NewAssetType, ui?: UITranslate): string {
  const label = ASSET_TYPE_LABELS[type];
  return ui ? translateFixedUIText(label, ui) : label;
}

export function taskAssetSourceLabel(source: string, ui?: UITranslate): string {
  const label = TASK_ASSET_SOURCE_LABELS[source] ?? source;
  return ui ? translateFixedUIText(label, ui) : label;
}
