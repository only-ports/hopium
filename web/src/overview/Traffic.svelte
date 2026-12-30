<!-- How much went through: a column for every day or hour, and who used it. -->
<script lang="ts">
  import type { Traffic } from "../api.ts";
  import { fleet } from "../fleet.svelte.ts";
  import Section from "../parts/Section.svelte";
  import Segmented from "../parts/Segmented.svelte";
  import { amount } from "../units.ts";
  import { t, words } from "../words.svelte.ts";

  let { traffic, days, onchange }: { traffic?: Traffic; days: number; onchange: (days: number) => void } = $props();
  const HEIGHT = 170;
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
  /** Lines of the scale with round numbers, up to the first one above the highest column. */
  const lines = $derived.by(() => {
    const most = Math.max(...bars.map((b) => b.bytes), 1);
    const rough = most / 4;
    const zeros = 10 ** Math.floor(Math.log10(rough));
    const by = [1, 2, 5, 10].map((n) => n * zeros).find((n) => n >= rough * 0.8)!;
    return Array.from({ length: Math.ceil(most / by) + 1 }, (_, i) => i * by);
  });
  const top = $derived(lines.at(-1)!);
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
  const options = $derived([
    { value: "1", label: t("traffic.day") },
    { value: "30", label: t("traffic.month") },
  ]);

  /** The column under the pointer: the whole height counts, also above a low one. */
  function point(e: PointerEvent) {
    const box = (e.currentTarget as Element).getBoundingClientRect();
    const i = Math.floor((e.clientX - box.left - LEFT) / step);
    over = i >= 0 && i < bars.length ? i : undefined;
  }

  function press(e: KeyboardEvent) {
    const by = { ArrowLeft: -1, ArrowRight: 1 }[e.key];
    if (!by) return;
    e.preventDefault();
    over = Math.max(0, Math.min(bars.length - 1, (over ?? bars.length) + by));
  }

  const TIP = 190;
  /** The last column stays in the box while it fades away. */
  let last = $state(0);
  $effect(() => {
    if (over !== undefined) last = over;
  });
  const tip = $derived(bars[last]);
  const tipAt = $derived.by(() => {
    const [middle, side] = [x(last) + step / 2, 12];
    return middle + side + TIP > width ? Math.max(0, middle - side - TIP) : middle + side;
  });
  const tipPeople = $derived.by(() => {
    if (!tip) return [];
    const sums = new Map<string, number>();
    for (const r of own) if (r.at === tip.at) sums.set(r.profile, (sums.get(r.profile) ?? 0) + r.bytes);
    return [...sums].map(([id, bytes]) => ({ id, name: fleet.profile(id)?.name ?? id, bytes })).sort((a, b) => b.bytes - a.bytes).slice(0, 4);
  });
</script>

{#snippet actions()}<Segmented label={t("traffic.title")} {options} value={String(days)} onchange={(v) => onchange(Number(v))} />{/snippet}

<Section title={t("traffic.title")} icon="chart" {actions}>
  {#if total}
    <p class="total"><b>{amount(total)}</b> <span class="muted">{t(days === 1 ? "traffic.lastDay" : "traffic.lastMonth")}</span></p>
    <div class="chart" bind:clientWidth={width}>
      <!-- svelte-ignore a11y_no_noninteractive_tabindex, a11y_no_noninteractive_element_interactions -->
      <svg {width} height={HEIGHT + 24} role="img" tabindex="0" aria-label={t("traffic.total", { amount: amount(total) })} onpointermove={point} onpointerdown={point} onpointerleave={() => (over = undefined)} onkeydown={press} onblur={() => (over = undefined)}>
        {#if over !== undefined}<rect class="chart-over" x={x(over)} y={0} width={step} height={HEIGHT} rx="3" />{/if}
        {#each lines as line (line)}
          <line class="chart-line" x1={LEFT} x2={width} y1={y(line)} y2={y(line)} />
          <text class="chart-text" x={LEFT - 8} y={y(line) + 4} text-anchor="end">{amount(line)}</text>
        {/each}
        {#each bars as b, i (b.at)}
          {#if b.bytes}<path class={["chart-bar", { dim: over !== undefined && over !== i }]} d="M{x(i) + 1.5} {HEIGHT}V{Math.min(HEIGHT - 1, y(b.bytes) + 3)}q0 -3 3 -3h{Math.max(0, step - 9)}q3 0 3 3V{HEIGHT}z" />{/if}
        {/each}
        {#each ticks as i (i)}<text class="chart-text" x={x(i) + step / 2} y={HEIGHT + 18} text-anchor={i === bars.length - 1 ? "end" : "middle"}>{words.short(bars[i].at, traffic!.piece < 86400)}</text>{/each}
      </svg>
      {#if tip}
        <div class={["chart-tip", { shown: over !== undefined }]} style:width="{TIP}px" style:transform="translateX({tipAt}px)" aria-live="polite">
          <span class="muted">{words.short(tip.at, traffic!.piece < 86400)}</span>
          <b>{amount(tip.bytes)}</b>
          {#if tipPeople.length > 1}<ul>{#each tipPeople as p (p.id)}<li><span>{p.name}</span><span>{amount(p.bytes)}</span></li>{/each}</ul>{/if}
        </div>
      {/if}
    </div>
    <ul class="shares">
      {#each people.slice(0, 6) as p (p.id)}
        <li>{#if p.isHere}<a class="share-name" href="/access/{p.id}">{p.name}</a>{:else}<span class="share-name muted">{p.name}</span>{/if}<span class="share-bar" role="presentation"><span style:width="{(p.bytes / people[0].bytes) * 100}%"></span></span><span class="share-amount">{amount(p.bytes)}</span></li>
      {/each}
    </ul>
  {:else if traffic}<p class="muted">{t("traffic.none")}</p>{/if}
</Section>
