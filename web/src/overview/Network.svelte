<!-- Clients, servers and the internet with the traffic between them. A thicker line has carried more. -->
<script lang="ts">
  import type { Traffic } from "../api.ts";
  import { fleet, healthOf } from "../fleet.svelte.ts";
  import Section from "../parts/Section.svelte";
  import { amount } from "../units.ts";
  import { t } from "../words.svelte.ts";

  let { traffic }: { traffic?: Traffic } = $props();
  const [BOX, ROW, HIGH] = [150, 64, 40];
  let width = $state(720);
  const CLIENTS = "clients";
  const INTERNET = "internet";

  type Edge = { from: string; to: string; bytes: number };

  const edges = $derived.by(() => {
    const all = new Map<string, Edge>();
    const add = (from: string, to: string, bytes = 0) => {
      const key = `${from}>${to}`;
      const one = all.get(key) ?? { from, to, bytes: 0 };
      one.bytes += bytes;
      all.set(key, one);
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
      add(row.link || CLIENTS, row.server, row.bytes);
      came.set(row.server, (came.get(row.server) ?? 0) + row.bytes);
      if (row.link) left.set(row.link, (left.get(row.link) ?? 0) + row.bytes);
    }
    // What came in and was not passed on has gone out here.
    for (const [server, bytes] of came) add(server, INTERNET, Math.max(0, bytes - (left.get(server) ?? 0)));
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
  const rows = $derived(Math.max(...columns.map((c) => c.length)));
  const height = $derived(rows * ROW);
  const wide = $derived(Math.max(width, columns.length * (BOX + 40)));
  const spots = $derived(new Map(columns.flatMap((c, i) => c.map((id, k) => [id, { x: i * ((wide - BOX) / (columns.length - 1)), y: (height - c.length * ROW) / 2 + k * ROW + (ROW - HIGH) / 2 }] as const))));
  const most = $derived(Math.max(...edges.map((e) => e.bytes), 1));
  const thick = (bytes: number) => (bytes ? 1.5 + 8 * Math.sqrt(bytes / most) : 1);
  const nameOf = (id: string) => (id === CLIENTS ? t("chain.phones") : id === INTERNET ? t("chain.internet") : (fleet.server(id)?.name ?? id));
  const cut = (text: string) => (text.length > 17 ? text.slice(0, 16) + "…" : text);

  function curve({ from, to }: Edge) {
    const [a, b] = [spots.get(from), spots.get(to)];
    if (!a || !b) return "";
    const [x1, y1, x2, y2] = [a.x + BOX, a.y + HIGH / 2, b.x, b.y + HIGH / 2];
    // Back to an earlier column: around from below.
    if (x2 < x1) return `M${a.x + BOX / 2} ${a.y + HIGH}C${a.x + BOX / 2} ${a.y + HIGH + 24} ${b.x + BOX / 2} ${b.y + HIGH + 24} ${b.x + BOX / 2} ${b.y + HIGH}`;
    const middle = (x1 + x2) / 2;
    return `M${x1} ${y1}C${middle} ${y1} ${middle} ${y2} ${x2} ${y2}`;
  }
</script>

<Section title={t("traffic.map")} icon="route">
  <div class="network" bind:clientWidth={width}>
    <svg width={wide} {height} role="img" aria-label={t("traffic.map")}>
      {#each edges as e (e.from + e.to)}<path class={["net-line", { quiet: !e.bytes }]} d={curve(e)} stroke-width={thick(e.bytes)}><title>{nameOf(e.from)} → {nameOf(e.to)}: {amount(e.bytes)}</title></path>{/each}
      {#each spots as [id, at] (id)}
        {const server = $derived(fleet.server(id))}
        {const isIll = $derived(server && ["danger", "warning"].includes(healthOf(server).level))}
        <g transform="translate({at.x} {at.y})">
          <rect class={["net-box", { end: !server, ill: isIll }]} width={BOX} height={HIGH} rx="6" />
          {#if server}<a href="/servers/{id}"><text class="net-name" x={BOX / 2} y={HIGH / 2 + 5} text-anchor="middle">{cut(nameOf(id))}</text></a>{:else}<text class="net-name" x={BOX / 2} y={HIGH / 2 + 5} text-anchor="middle">{nameOf(id)}</text>{/if}
        </g>
      {/each}
    </svg>
  </div>
</Section>
