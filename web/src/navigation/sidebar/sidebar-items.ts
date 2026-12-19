import {
  Activity,
  Ban,
  BellRing,
  Bot,
  Box,
  Brain,
  Bug,
  CalendarClock,
  ClipboardList,
  FolderOpen,
  FolderSync,
  LayoutDashboard,
  type LucideIcon,
  MessageSquare,
  Network,
  Plug,
  Radio,
  Repeat,
  ScrollText,
  Settings2,
  ShieldAlert,
  Sparkles,
  Target,
  Terminal,
  Wrench,
} from "lucide-react";

export type NavBadge = "new" | "soon";

export interface NavSubItem {
  id: string;
  title: string;
  url: string;
  icon?: LucideIcon;
  badge?: NavBadge;
  disabled?: boolean;
  newTab?: boolean;
}

interface NavItemBase {
  id: string;
  title: string;
  icon?: LucideIcon;
  badge?: NavBadge;
  disabled?: boolean;
  newTab?: boolean;
}

export interface NavMainLinkItem extends NavItemBase {
  url: string;
  subItems?: never;
}

export interface NavMainParentItem extends NavItemBase {
  subItems: NavSubItem[];
}

export type NavMainItem = NavMainLinkItem | NavMainParentItem;

export interface NavGroup {
  id: number;
  label?: string;
  items: NavMainItem[];
}

export const sidebarItems: NavGroup[] = [
  {
    id: 1,
    label: "Funcionalidades",
    items: [
      { id: "dashboard", title: "Painel", url: "/dashboard", icon: LayoutDashboard },
      { id: "chat", title: "Chat", url: "/chat", icon: MessageSquare },
      { id: "tasks", title: "Tarefas", url: "/function/tasks", icon: Target },
      { id: "schedules", title: "Agendamentos", url: "/function/schedules", icon: CalendarClock },
      { id: "findings", title: "Achados", url: "/function/findings", icon: Bug },
      { id: "traffic", title: "Tráfego", url: "/function/traffic", icon: Activity },
      { id: "repeater", title: "Repeater", url: "/function/repeater", icon: Repeat },
      { id: "commands", title: "Execuções", url: "/function/commands", icon: Terminal },
      { id: "llm-records", title: "Gravações LLM", url: "/function/llm-records", icon: Radio },
      { id: "assets", title: "Ativos", url: "/function/assets", icon: Network },
      { id: "sync", title: "Sincronização de Ativos", url: "/function/sync", icon: FolderSync },
      { id: "workspace", title: "Espaço de Trabalho", url: "/function/workspace", icon: FolderOpen },
    ],
  },
  {
    id: 2,
    label: "Sistema",
    items: [
      { id: "llm", title: "LLM", url: "/system/llm", icon: Brain },
      { id: "agents", title: "Agentes", url: "/system/agents", icon: Bot },
      { id: "mcp", title: "MCP", url: "/system/mcp", icon: Plug },
      { id: "skills", title: "Skills", url: "/system/skills", icon: Sparkles },
      { id: "tools", title: "Ferramentas", url: "/system/tools", icon: Wrench },
      { id: "notify", title: "Notificações", url: "/system/notify", icon: BellRing },
      { id: "intercept", title: "Regras de Interceptação", url: "/system/intercept", icon: ShieldAlert },
      { id: "asset-intercept", title: "Interceptação de Ativos", url: "/system/intercept/assets", icon: Ban },
      { id: "approvals", title: "Histórico de Aprovação", url: "/system/intercept/approvals", icon: ClipboardList },
      { id: "sandbox", title: "Sandbox", url: "/system/sandbox", icon: Box },
      { id: "proxy", title: "Proxy e Egresso", url: "/system/proxy", icon: Radio },
      { id: "logs", title: "Logs", url: "/system/logs", icon: ScrollText },
      { id: "settings", title: "Configurações", url: "/system/settings", icon: Settings2 },
    ],
  },
];

// Rebuild display labels when the active language changes; IDs and URLs stay stable.
export function getSidebarItems(t: (key: string) => string): NavGroup[] {
  return sidebarItems.map((group) => ({
    ...group,
    label: t(group.id === 1 ? "nav.features" : "nav.system"),
    items: group.items.map((item) => ({
      ...item,
      title: t(`nav.${item.id}`),
      ...(item.subItems ? { subItems: item.subItems.map((sub) => ({ ...sub, title: t(`nav.${sub.id}`) })) } : {}),
    })),
  }));
}
