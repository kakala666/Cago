// The UI's own texts, in Chinese and English. The language is decided by the
// Go side and handed over at start (docs/ARCHITECTURE.md §9); texts of
// cagod's reason codes come translated from Go.
import { createInstance, type i18n as I18n } from "i18next";
import { initReactI18next, useTranslation } from "react-i18next";
import en from "./en.json";
import zh from "./zh.json";

export type Lang = "zh" | "en";

export const resources = { zh: { translation: zh }, en: { translation: en } } as const;

declare module "i18next" {
  interface CustomTypeOptions {
    defaultNS: "translation";
    resources: { translation: typeof zh };
  }
}

/** Returns an i18next instance in lang ("zh" or "en"; anything else is English). */
export async function createI18n(lang: string): Promise<I18n> {
  const i18n = createInstance();
  await i18n.use(initReactI18next).init({
    resources,
    lng: lang === "zh" ? "zh" : "en",
    fallbackLng: "en",
    interpolation: { escapeValue: false },
  });
  return i18n;
}

export { I18nextProvider, useTranslation } from "react-i18next";

/**
 * Picks a Tool's or Template's description in the UI's language: the
 * Chinese one in Chinese if there is one, otherwise the English one (or the
 * only one a user's file has).
 */
export function useDescription(): (english: string, chinese: string) => string {
  const { i18n } = useTranslation();
  return (english, chinese) => (i18n.language === "zh" && chinese !== "" ? chinese : english);
}
