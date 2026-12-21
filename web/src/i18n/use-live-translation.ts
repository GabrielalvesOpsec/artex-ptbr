"use client";

import { useMemo } from "react";

import { useTranslation } from "react-i18next";

import { inlineDictionary } from "./inline-dictionary";

// Tipos de locale suportados pelo fork (pt-BR eh o padrao).
export type AppLocale = "pt-BR" | "en" | "zh-CN";

// Keep react-i18next's reactive t for rendering (including React Compiler caches).
// Lifecycle callbacks can use liveT without refetching editable settings on a
// language change; it reads the current language when each callback runs.
export function useLiveTranslation() {
  const translation = useTranslation();
  const { t, i18n } = translation;
  const liveT = useMemo(() => i18n.t.bind(i18n), [i18n]);
  // Read reactive `t` so React Compiler invalidates memo caches on language switches.
  const resolved = (i18n.resolvedLanguage ?? i18n.language ?? "") as AppLocale;
  const isPt = /^pt/i.test(resolved);
  const isEn = /^en(?:-|$)/i.test(resolved);
  const locale: AppLocale = isPt ? "pt-BR" : isEn ? "en" : "zh-CN";
  return { ...translation, liveT, locale, isPt, isEn };
}

/**
 * Traduz uma string inline usada em chamadas L(zh, en) dispersas.
 *
 * - locale "pt-BR": consulta o dicionário EN->pt-BR (inlineDictionary);
 *   ausente cai para o inglês (fail-closed, nunca exibe chinês).
 * - locale "en": retorna o texto em inglês.
 * - locale "zh-CN": retorna o texto em chinês (zh).
 *
 * Templates dinâmicos ({{v0}}, {{count}} etc.) são preservados porque o
 * dicionário é gerado a partir das mesmas strings com placeholders mascarados.
 */
export function translateInline(zh: string, en: string, locale: AppLocale, pt?: string): string {
  if (locale === "en") return en;
  if (locale === "zh-CN") return zh;
  // pt-BR (padrao): traducao explicita -> dicionario -> fallback em ingles.
  return pt ?? inlineDictionary[en] ?? en;
}
