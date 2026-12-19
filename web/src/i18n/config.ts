export const DEFAULT_LOCALE = "pt-BR";
export const SUPPORTED_LOCALES = ["pt-BR", "en", "zh-CN"] as const;
export type AppLocale = (typeof SUPPORTED_LOCALES)[number];
export const LOCALE_STORAGE_KEY = "artex_locale";

// Mapeia qualquer valor de idioma para um locale suportado.
// pt* -> pt-BR, en* -> en, zh* -> zh-CN, invalido/outro -> pt-BR (padrao do fork).
export function resolveLocale(value: string | null | undefined): AppLocale {
  const v = (value ?? "").toLowerCase();
  if (/^pt/.test(v)) return "pt-BR";
  if (/^en/.test(v)) return "en";
  if (/^zh/.test(v)) return "zh-CN";
  return DEFAULT_LOCALE;
}
