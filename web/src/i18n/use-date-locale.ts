"use client";

import { enUS } from "date-fns/locale/en-US";
import { zhCN } from "date-fns/locale/zh-CN";
import { ptBR } from "date-fns/locale/pt-BR";

import { useLiveTranslation } from "./use-live-translation";

export function useDateLocale() {
  const { locale } = useLiveTranslation();
  return {
    locale,
    dateLocale: locale === "en" ? enUS : locale === "pt-BR" ? ptBR : zhCN,
    datePattern:
      locale === "en"
        ? "MMM d, yyyy"
        : locale === "pt-BR"
        ? "d/M/yyyy"
        : "yyyy年M月d日",
  };
}
