<!-- How much of a limit is gone, or how much went through this month. -->
<script lang="ts">
  import { amount } from "../units.ts";
  import { t } from "../words.svelte.ts";

  let { used, limit, note = "", isShort = false }: { used: number; limit: number; note?: string; isShort?: boolean } = $props();
  const part = $derived(limit ? Math.min(100, (used / limit) * 100) : 0);
</script>

<div class={["usage", { short: isShort }]}>
  <span>{amount(used)}{#if limit}{" "}<span class="muted">/ {amount(limit)}</span>{:else if !isShort}{" "}<span class="muted">{t("limit.thisMonth")}</span>{/if}{#if note}{" "}<span class="muted small">{note}</span>{/if}</span>
  {#if limit}<span class={["usage-bar", { full: part >= 100, most: part >= 80 }]} role="presentation"><span style:width="{part}%"></span></span>{/if}
</div>
