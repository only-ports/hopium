<script lang="ts">
  import { toasts } from "../toasts.svelte.ts";
  import { t } from "../words.svelte.ts";
</script>

<div class="toast-place" role="status">
  {#if toasts.now}
    {const { text, undo } = $derived(toasts.now)}
    <div class="toast"><span>{text}</span>{#if undo}<button class="toast-button" type="button" onclick={() => { toasts.hide(); undo(); }}>{t("undo")}</button>{/if}</div>
  {/if}
</div>
