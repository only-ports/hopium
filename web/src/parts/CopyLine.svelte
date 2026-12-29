<!-- A link, a command or a key with a button. `isTall` shows a long one as a whole. -->
<script lang="ts">
  import { t } from "../words.svelte.ts";
  import Icon from "./Icon.svelte";

  type Props = { value: string; label: string; isTall?: boolean; isMain?: boolean; oncopy?: () => void };
  let { value, label, isTall = false, isMain = false, oncopy }: Props = $props();
  let isCopied = $state(false);
  let code: HTMLElement;

  async function copy() {
    oncopy?.();
    try {
      await navigator.clipboard.writeText(value);
    } catch {
      // No right to the clipboard here: select the text, the rest is one key.
      getSelection()?.selectAllChildren(code);
      return;
    }
    isCopied = true;
    setTimeout(() => (isCopied = false), 2500);
  }
</script>

<div class={["copy-line", { tall: isTall }]}>
  <code class="copy-value" dir="ltr" bind:this={code}>{value}</code>
  <button class={["button", isMain ? "primary" : "secondary"]} type="button" aria-label="{isCopied ? t('copied') : t('copy')}: {label}" onclick={copy}><Icon name={isCopied ? "check" : "copy"} />{isCopied ? t("copied") : t("copy")}</button>
</div>
