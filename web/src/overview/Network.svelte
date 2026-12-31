<!-- Clients, servers and the internet with the traffic between them. A thicker line has carried more. -->
<script lang="ts">
  import type { Traffic } from "../api.ts";
  import { fleet, healthOf } from "../fleet.svelte.ts";
  import Section from "../parts/Section.svelte";
  import { amount } from "../units.ts";
  import { t } from "../words.svelte.ts";
  import { HIGH, layout, type Edge } from "./layout.ts";

  let { traffic }: { traffic?: Traffic } = $props();
  let width = $state(720);
  const CLIENTS = "clients";
  const INTERNET = "internet";

  const edges = $derived.by(() => {
    const all = new Map<string, Edge>();
    const add = (from: string, to: string) => all.set(`${from}>${to}`, { from, to, bytes: 0 });
    /** What went over a way that no route has any more is not in the picture. */
    const count = (from: string, to: string, bytes: number) => {
      const one = all.get(`${from}>${to}`);
      if (one) one.bytes += bytes;
    };
    for (const r of fleet.state?.routes ?? []) {
      if (r.off) continue;
      r.places.forEach((place, i) => place.forEach((s) => {
        if (!i) add(CLIENTS, s);
        const next = r.places[i + 1];
        if (next) for (const n of next) add(s, n);
        else add(s, INTERNET);
      }));
    }
    const [came, left] = [new Map<string, number>(), new Map<string, number>()];
    for (const row of traffic?.rows ?? []) {
      if (!fleet.server(row.server)) continue;
      if (row.link && !fleet.server(row.link)) continue;
      count(row.link || CLIENTS, row.server, row.bytes);
      came.set(row.server, (came.get(row.server) ?? 0) + row.bytes);
      if (row.link) left.set(row.link, (left.get(row.link) ?? 0) + row.bytes);
    }
    // What came in and was not passed on has gone out here.
    for (const [server, bytes] of came) count(server, INTERNET, Math.max(0, bytes - (left.get(server) ?? 0)));
    return [...all.values()];
  });

  /** A server stands in the column after the last one that sends traffic to it. */
  const columns = $derived.by(() => {
    const depth = new Map<string, number>();
    for (const r of fleet.state?.routes ?? []) if (!r.off) r.places.forEach((place, i) => place.forEach((s) => depth.set(s, Math.max(depth.get(s) ?? 0, i))));
    const out: string[][] = [];
    for (const s of fleet.servers) if (depth.has(s.id)) (out[depth.get(s.id)!] ??= []).push(s.id);
    return [[CLIENTS], ...out.filter(Boolean), [INTERNET]];
  });
  /** On a narrow screen the boxes are smaller, and only a long chain has to be moved aside. */
  const between = $derived(width < 500 ? 30 : 56);
  const box = $derived(Math.max(76, Math.min(150, (width - 1 - between * (columns.length - 1)) / columns.length)));
  const wide = $derived(Math.max(width - 1, columns.length * box + between * (columns.length - 1)));
  const picture = $derived(layout(columns, edges, wide, box));
  const nameOf = (id: string) => (id === CLIENTS ? t("chain.phones") : id === INTERNET ? t("chain.internet") : (fleet.server(id)?.name ?? id));
  const cut = (text: string) => {
    const most = Math.floor((box - 14) / 8);
    return text.length > most ? text.slice(0, most - 1) + "…" : text;
  };
</script>

<Section title={t("traffic.map")} icon="route">
  <div class="network" bind:clientWidth={width}>
    <svg width={wide + 1} height={picture.height} viewBox="-0.5 0 {wide + 1} {picture.height}" role="img" aria-label={t("traffic.map")}>
      {#each picture.lines as e (`${e.from}>${e.to}`)}<path class={["net-line", { quiet: !e.bytes }]} d={e.path} stroke-width={e.thick}><title>{nameOf(e.from)} → {nameOf(e.to)}: {amount(e.bytes)}</title></path>{/each}
      {#each picture.boxes as { id, x, y } (id)}
        {const server = $derived(fleet.server(id))}
        {const isIll = $derived(server && ["danger", "warning"].includes(healthOf(server).level))}
        <g transform="translate({x} {y})">
          <rect class={["net-box", { end: !server, ill: isIll }]} width={box} height={HIGH} rx="6" />
          {#if server}<a href="/servers/{id}"><text class="net-name" x={box / 2} y={HIGH / 2 + 5} text-anchor="middle">{cut(nameOf(id))}</text></a>{:else}<text class="net-name" x={box / 2} y={HIGH / 2 + 5} text-anchor="middle">{cut(nameOf(id))}</text>{/if}
        </g>
      {/each}
    </svg>
  </div>
</Section>
