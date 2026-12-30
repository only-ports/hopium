<!-- When access ends: usual terms in one press, or any day. -->
<script lang="ts">
  import { t, words } from "../words.svelte.ts";
  import Info from "./Info.svelte";
  import Segmented from "./Segmented.svelte";

  let { value = $bindable(), label = t("until.label"), usual = "" }: { value: string; label?: string; /** What holds without an own day: the one of the group. */ usual?: string } = $props();
  const id = $props.id();
  const terms = { month: 30, quarter: 90, year: 365 };
  type Term = keyof typeof terms | "none" | "day";
  const after = (days: number) => new Date(Date.now() + days * 86_400_000).toISOString().slice(0, 10);
  let isOwn = $state(false);
  const term = $derived.by((): Term => {
    if (!value && !isOwn) return "none";
    if (isOwn) return "day";
    return (Object.keys(terms) as (keyof typeof terms)[]).find((k) => after(terms[k]) === value) ?? "day";
  });
  const left = $derived(value ? Math.round((Date.parse(value) - Date.parse(after(0))) / 86_400_000) : 0);
  const options = $derived([
    { value: "none", label: usual ? t("until.group") : t("until.none") },
    { value: "month", label: t("until.month") },
    { value: "quarter", label: t("until.quarter") },
    { value: "year", label: t("until.year") },
    { value: "day", label: t("until.day") },
  ] satisfies { value: Term; label: string }[]);

  function choose(next: Term) {
    isOwn = next === "day";
    if (next === "none") value = "";
    else if (next !== "day") value = after(terms[next]);
    else value ||= after(30);
  }
</script>

<div class="field">
  <span class="label-line"><span class="field-label" id="{id}-label">{label}</span><Info text={t("until.info")} /></span>
  <Segmented {label} {options} value={term} onchange={choose} />
  {#if term === "day"}<input class="input date" type="date" aria-labelledby="{id}-label" bind:value />{/if}
  {#if value}<p class="field-hint">{t("until.shown", { date: words.day(value) })}{left > 0 ? `, ${t("until.left", { count: left })}` : ""}</p>{:else if usual}<p class="field-hint">{t("until.shown", { date: words.day(usual) })}</p>{/if}
</div>
