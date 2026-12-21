import catalog from "./screen-catalog.json";
import type { UITranslate } from "./use-ui-translation";

// Translate only product-authored messages at explicit UI boundaries. Never run
// this over reports, prompts, request bodies, user names or arbitrary AI output.
const fixedKeys = new Map(Object.entries(catalog).map(([key, pair]) => [pair[0], key]));

export function translateFixedUIText(text: string, ui: UITranslate): string {
  const key = fixedKeys.get(text);
  if (key) return ui(key);
  const limit = /^(?:最多 (\d+) 个字符|(?:no )?m[áa]ximo (\d+) caracteres)$/i.exec(text.trim());
  if (limit) return ui("screen.scopeCharacterLimit", { count: Number(limit[1] ?? limit[2]) });
  return text;
}

export function repeaterGroupLabel(group: { id: string; name: string }, ui: UITranslate): string {
  if (group.id === "default" && (group.name === "默认" || /^padr[ãa]o$/i.test(group.name.trim()))) {
    return translateFixedUIText("默认", ui);
  }
  return group.name;
}
