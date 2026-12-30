<!-- Copies something long that nobody has to read. -->
<script lang="ts">
  import { toasts } from "../toasts.svelte.ts";
  import { t } from "../words.svelte.ts";
  import Icon from "./Icon.svelte";

  let { value, label, text = t("copy"), isMain = false }: { value: string; label: string; text?: string; isMain?: boolean } = $props();
  let isCopied = $state(false);

  async function copy() {
    try {
      await navigator.clipboard.writeText(value);
    } catch {
      toasts.show(t("copyFailed"));
      return;
    }
    isCopied = true;
    setTimeout(() => (isCopied = false), 2000);
  }
</script>

<button class={["button", isMain ? "primary" : "secondary"]} type="button" aria-label="{isCopied ? t('copied') : text}: {label}" onclick={copy}><Icon name={isCopied ? "check" : "copy"} />{isCopied ? t("copied") : text}</button>
