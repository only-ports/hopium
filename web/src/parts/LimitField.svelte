<!-- How much traffic: a number and for how long. -->
<script lang="ts">
  import type { Limit } from "../units.ts";
  import { t } from "../words.svelte.ts";
  import Field from "./Field.svelte";

  let { value = $bindable(), label = t("limit.label"), error = "" }: { value: Limit; label?: string; error?: string } = $props();
</script>

<Field {label} hint={value.per === "none" ? "" : t("limit.hint")} {error}>
  {#snippet children(field)}
    <div class="with-button">
      {#if value.per !== "none"}<input class="input amount" inputmode="decimal" maxlength="9" aria-label={label} {...field} bind:value={value.amount} />{/if}
      <select class="input select" aria-label={label} id={value.per === "none" ? field.id : undefined} bind:value={value.per}><option value="none">{t("limit.none")}</option><option value="month">{t("limit.month")}</option><option value="once">{t("limit.once")}</option></select>
    </div>
  {/snippet}
</Field>
