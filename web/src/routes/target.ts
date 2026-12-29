import type { Exit, Route, Rule, Server, Target } from "../api.ts";
import { fleet } from "../fleet.svelte.ts";
import { t } from "../words.svelte.ts";

/** Where traffic can leave: a list for a select. The value is a text, because a select knows nothing else. */
export type Choice = { value: string; label: string; target: Target };

const to = (some: Partial<Target>): Target => ({ block: false, leave: "", exit: "", ...some });

export const LAST = to({ leave: "last" });
export const nameOf = (id: string) => fleet.server(id)?.name ?? id;
export const filterOf = (id: string) => fleet.state?.filters.find((f) => f.id === id);
export const setOf = (id: string) => fleet.state?.ruleSets.find((s) => s.id === id);

export function exitOf(id: string): { exit: Exit; server: Server } | undefined {
  for (const server of fleet.servers) {
    const exit = server.exits.find((x) => x.id === id);
    if (exit) return { exit, server };
  }
}

/** With a route only its own servers are there, a set can name all of them. */
export function choicesOf(route?: Pick<Route, "places">): Choice[] {
  const servers = fleet.servers.filter((s) => !route || route.places.flat().includes(s.id));
  const isLong = !route || route.places.length > 1;
  return [
    { value: "last", label: t("rules.last"), target: LAST },
    ...(isLong ? [{ value: "first", label: t("rules.first"), target: to({ leave: "first" }) }] : []),
    ...(servers.length > 1 ? servers.map((s) => ({ value: `leave:${s.id}`, label: t("rules.server", { name: s.name }), target: to({ leave: s.id }) })) : []),
    ...servers.flatMap((s) => s.exits.map((x) => ({ value: `exit:${x.id}`, label: t("rules.exit", { exit: x.name, name: s.name }), target: to({ exit: x.id }) }))),
    { value: "block", label: t("rules.block"), target: to({ block: true }) },
  ];
}

export function valueOf(x: Target): string {
  if (x.block) return "block";
  if (x.exit) return `exit:${x.exit}`;
  return x.leave === "first" ? "first" : x.leave && x.leave !== "last" ? `leave:${x.leave}` : "last";
}

/** Filters that stand above in the same rules: a second one never works. */
export function coveredBy(rules: Rule[]): boolean[] {
  const seen = new Set<string>();
  return rules.map((r) => {
    if (r.set) {
      for (const inner of setOf(r.set)?.rules ?? []) seen.add(inner.filter);
      return false;
    }
    const isCovered = seen.has(r.filter);
    seen.add(r.filter);
    return isCovered;
  });
}

export const routesWith = (match: (r: Rule) => boolean): Route[] => fleet.state?.routes.filter((r) => r.rules.some(match)) ?? [];

/** Servers of a route in a line: "Warsaw", then "Paris / Oslo". */
export const pathOf = (route: Pick<Route, "places">) => route.places.map((p) => p.map(nameOf).join(" / ")).join(" → ");
