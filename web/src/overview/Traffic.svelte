<!-- How much went through: a column for every day or hour, and who used it. -->
<script lang="ts">
  import type { Traffic } from "../api.ts";
  import { fleet } from "../fleet.svelte.ts";
  import Section from "../parts/Section.svelte";
  import Segmented from "../parts/Segmented.svelte";
  import { amount } from "../units.ts";
  import { t, words } from "../words.svelte.ts";

  let { traffic, days, onchange }: { traffic?: Traffic; days: number; onchange: (days: number) => void } = $props();
  const HEIGHT = 150;
  let width = $state(600);
  let over = $state<number>();

  const own = $derived(traffic?.rows.filter((r) => !r.link) ?? []);
  const count = $derived(days <= 2 ? days * 24 : days);
  const bars = $derived.by(() => {
    if (!traffic) return [];
    const sums = new Map<number, number>();
    for (const r of own) sums.set(r.at, (sums.get(r.at) ?? 0) + r.bytes);
    return Array.from({ length: count }, (_, i) => ({ at: traffic.from + i * traffic.piece, bytes: sums.get(traffic.from + i * traffic.piece) ?? 0 }));
  });
  const total = $derived(own.reduce((sum, r) => sum + r.bytes, 0));
  /** The top of the scale: 1, 2 or 5 with zeros, so that the line has a round number. */
  const top = $derived.by(() => {
    const most = Math.max(...bars.map((b) => b.bytes), 1);
    const step = 10 ** Math.floor(Math.log10(most));
    return [1, 2, 5, 10].map((n) => n * step).find((n) => n >= most)!;
  });
  const people = $derived.by(() => {
    const sums = new Map<string, number>();
    for (const r of own) sums.set(r.profile, (sums.get(r.profile) ?? 0) + r.bytes);
    return [...sums].map(([id, bytes]) => ({ id, name: fleet.profile(id)?.name ?? id, isHere: !!fleet.profile(id), bytes })).sort((a, b) => b.bytes - a.bytes);
  });

  const LEFT = 56;
  const step = $derived((width - LEFT) / Math.max(1, bars.length));
  const x = (i: number) => LEFT + i * step;
  const y = (bytes: number) => HEIGHT - (bytes / top) * (HEIGHT - 8);
  const ticks = $derived(bars.map((_, i) => i).filter((i) => (bars.length - 1 - i) % Math.ceil(bars.length / Math.max(2, Math.floor(width / 110))) === 0));
  const shown = $derived(over === undefined ? undefined : bars[over]);
  const options = $derived([
    { value: "1", label: t("traffic.day") },
    { value: "30", label: t("traffic.month") },
  ]);

  function point(e: PointerEvent) {
    const box = (e.currentTarget as Element).getBoundingClientRect();
    const i = Math.floor((e.clientX - box.left - LEFT) / step);
    over = i >= 0 && i < bars.length ? i : undefined;
  }
</script>

{#snippet actions()}<Segmented label={t("traffic.title")} {options} value={String(days)} onchange={(v) => onchange(Number(v))} />{/snippet}

<Section title={t("traffic.title")} {actions}>
  <p class="chart-head" aria-live="polite">{#if shown}<b>{amount(shown.bytes)}</b> <span class="muted">{words.short(shown.at, traffic!.piece < 86400)}</span>{:else}<b>{total ? amount(total) : ""}</b> <span class="muted">{total ? t(days === 1 ? "traffic.day" : "traffic.month") : traffic ? t("traffic.none") : ""}</span>{/if}</p>
  {#if total}
    <div class="chart" bind:clientWidth={width}>
      <!-- svelte-ignore a11y_no_noninteractive_element_interactions -->
      <svg {width} height={HEIGHT + 24} role="img" aria-label={t("traffic.total", { amount: amount(total) })} onpointermove={point} onpointerleave={() => (over = undefined)}>
        {#each [0, 0.5, 1] as part (part)}
          <line class="chart-line" x1={LEFT} x2={width} y1={y(top * part)} y2={y(top * part)} />
          <text class="chart-text" x={LEFT - 8} y={y(top * part) + 4} text-anchor="end">{part ? amount(top * part) : "0"}</text>
        {/each}
        {#each bars as b, i (b.at)}
          {#if b.bytes}<path class={["chart-bar", { dim: over !== undefined && over !== i }]} d="M{x(i) + 1} {HEIGHT}V{Math.min(HEIGHT - 1, y(b.bytes) + 3)}q0 -3 3 -3h{Math.max(0, step - 8)}q3 0 3 3V{HEIGHT}z" />{/if}
        {/each}
        {#each ticks as i (i)}<text class="chart-text" x={x(i) + step / 2} y={HEIGHT + 18} text-anchor={i === bars.length - 1 ? "end" : "middle"}>{words.short(bars[i].at, traffic!.piece < 86400)}</text>{/each}
      </svg>
    </div>
    <ul class="shares">
      {#each people.slice(0, 6) as p (p.id)}
        <li>{#if p.isHere}<a class="share-name" href="/access/{p.id}">{p.name}</a>{:else}<span class="share-name muted">{p.name}</span>{/if}<span class="share-bar" role="presentation"><span style:width="{(p.bytes / people[0].bytes) * 100}%"></span></span><span class="share-amount">{amount(p.bytes)}</span></li>
      {/each}
    </ul>
  {:else if traffic}<p class="muted small">{t("traffic.waits")}</p>{/if}
</Section>
