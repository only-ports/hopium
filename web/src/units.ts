import { t, words } from "./words.svelte.ts";

/** 1500000000 is "1.5 GB", as traffic is sold. */
export function amount(bytes: number): string {
  if (!bytes) return "0";
  const steps = [
    [1e12, "units.tb"],
    [1e9, "units.gb"],
    [1e6, "units.mb"],
    [1e3, "units.kb"],
  ] as const;
  const [size, key] = steps.find(([size]) => bytes >= size) ?? steps[3];
  const n = bytes / size;
  return t(key, { n: words.number(n, n < 10 && size > 1e6 ? 1 : 0) });
}

/** "100 GB" of an event. */
export const sayAmount = (text: string) => text.replace(/ (MB|GB|TB)$/, (_, unit: string) => t(`units.${unit.toLowerCase() as "mb" | "gb" | "tb"}`, { n: "" }).replace(/^ */, " "));

/** "100 GB a month" from the file. */
export type Limit = { amount: string; per: "none" | "month" | "once" };

export function parseLimit(text: string): Limit {
  const m = /^([\d.]+) ?(MB|GB|TB)( a month| in all)?$/.exec(text);
  if (!m) return { amount: "", per: "none" };
  const n = Number(m[1]) * { MB: 0.001, GB: 1, TB: 1000 }[m[2]]!;
  return { amount: String(n), per: m[3] === " in all" ? "once" : "month" };
}

/** Returns undefined when the amount is not a number. */
export function writeLimit({ amount, per }: Limit): string | undefined {
  if (per === "none") return "";
  const n = Number(amount.replace(",", "."));
  if (!(n > 0 && n < 1e7)) return undefined;
  return `${Math.round(n * 1000) / 1000} GB ${per === "once" ? "in all" : "a month"}`;
}

/** What the numbers of a limit are for. */
export function limitNote(text: string): string {
  const { per } = parseLimit(text);
  return per === "none" ? "" : t(per === "once" ? "limit.inAll" : "limit.aMonth");
}
