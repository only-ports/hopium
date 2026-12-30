// The texts by key, in the format of i18next: "{{name}}" is a value, "days_one" and "days_other" are forms for a
// count. A text without a translation is shown in English.
import type { Problem } from "./api.ts";
import en from "./texts/en.json";
import usual from "./texts/problems.json";
import ru from "./texts/ru.json";

type Texts = { [key: string]: string | Texts };
type Plain<Key extends string> = Key extends `${infer Name}_${"one" | "other"}` ? Name : Key;
type PathOf<T> = { [Key in keyof T & string]: T[Key] extends string ? Plain<Key> : `${Key}.${PathOf<T[Key]>}` }[keyof T & string];
export type Key = PathOf<typeof en>;
export type Values = Record<string, string | number>;

export const languages = { en: "English", ru: "Русский" };
export type Language = keyof typeof languages;
const texts: Record<Language, Texts> = { en, ru };

const isLanguage = (code: string | null | undefined): code is Language => !!code && code in languages;

/** Only the first language of the browser counts: with "uk, ru, en" the panel is in English and not in Russian. */
function ofBrowser(): Language {
  const code = navigator.languages[0]?.split("-")[0].toLowerCase();
  return isLanguage(code) ? code : "en";
}

function find(from: Texts, key: string): string | undefined {
  let at: string | Texts | undefined = from;
  for (const part of key.split(".")) at = typeof at === "object" ? at[part] : undefined;
  return typeof at === "string" ? at : undefined;
}

function fill(text: string, values: Values = {}): string {
  return text.replace(/\{\{(\w+)\}\}/g, (all, name) => String(values[name] ?? all));
}

class Words {
  /** Before the login a choice changes only this browser. */
  language = $state<Language>(ofBrowser());

  constructor() {
    const own = localStorage.getItem("language");
    if (isLanguage(own)) this.language = own;
    this.#tell();
  }

  choose(language: Language) {
    this.language = language;
    localStorage.setItem("language", language);
    this.#tell();
  }

  /** The panel remembers the choice of its owner. */
  know(language: string) {
    if (isLanguage(language)) this.choose(language);
  }

  #tell() {
    document.documentElement.lang = this.language;
  }

  #find(key: string, count?: string | number): string | undefined {
    for (const language of [this.language, "en"] as const) {
      const form = typeof count === "number" ? find(texts[language], `${key}_${new Intl.PluralRules(language).select(count)}`) : undefined;
      const text = form ?? find(texts[language], key);
      if (text !== undefined) return text;
    }
  }

  has(key: string) {
    return this.#find(key) !== undefined;
  }

  say(key: Key, values?: Values): string {
    return fill(this.#find(key, values?.count) ?? key, values);
  }

  /** For keys that come from a protocol of the owner: `other` is what to show without a text. */
  maybe(key: string, other = ""): string {
    return this.#find(key) ?? other;
  }

  problem(p: Problem): string {
    const text = this.#find(`problems.${p.code}`) ?? (usual as Record<string, string>)[p.code] ?? p.code;
    const line = p.line ? this.say("line", { line: p.line }) + ": " : "";
    return line + fill(text, p.values);
  }

  /** What to look at when a problem has several usual reasons. */
  checks(p: Problem): string[] {
    const text = this.#find(`checks.${p.code}`);
    return text ? fill(text, p.values).split("\n") : [];
  }

  #format(options: Intl.DateTimeFormatOptions) {
    return new Intl.DateTimeFormat(this.language === "en" ? "en-GB" : this.language, { calendar: "gregory", numberingSystem: "latn", ...options });
  }

  number(n: number, digits = 0): string {
    return new Intl.NumberFormat(this.language === "en" ? "en-GB" : this.language, { numberingSystem: "latn", maximumFractionDigits: digits }).format(n);
  }

  /** Seconds since 1970, as the panel sends them. */
  moment(unix: number): string {
    const isOld = Date.now() / 1000 - unix > 300 * 86400;
    return this.#format({ day: "numeric", month: "short", year: isOld ? "numeric" : undefined, hour: "2-digit", minute: "2-digit" }).format(unix * 1000);
  }

  /** A day or an hour of a chart. */
  short(unix: number, isHour: boolean): string {
    return this.#format(isHour ? { hour: "2-digit", minute: "2-digit" } : { day: "numeric", month: "short", timeZone: "UTC" }).format(unix * 1000);
  }

  /** "2027-03-01" from the file. */
  day(date: string): string {
    return this.#format({ day: "numeric", month: "long", year: "numeric", timeZone: "UTC" }).format(Date.parse(date));
  }
}

export const words = new Words();
export const t = (key: Key, values?: Values) => words.say(key, values);
