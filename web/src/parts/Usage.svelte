<!-- How much of a limit is gone, or how much went through this month. -->
<script lang="ts">
  import { amount } from "../units.ts";
  import { t } from "../words.svelte.ts";

  let { used, limit, note = "" }: { used: number; limit: number; note?: string } = $props();
  const part = $derived(limit ? Math.min(100, (used / limit) * 100) : 0);
</script>

<div class="usage">
  <span>{limit ? t("limit.used", { used: amount(used), limit: amount(limit) }) : t("limit.month_used", { used: amount(used) })}{#if note}{" "}<span class="muted">{note}</span>{/if}</span>
  {#if limit}<span class={["usage-bar", { full: part >= 100, most: part >= 80 }]} role="presentation"><span style:width="{part}%"></span></span>{/if}
</div>
