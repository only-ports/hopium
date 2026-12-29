<!-- The native modal dialog: the browser keeps the focus inside, gives it back and closes on Escape. -->
<script lang="ts">
  import type { Snippet } from "svelte";
  import { t } from "../words.svelte.ts";
  import Icon from "./Icon.svelte";

  type Props = { open: boolean; title: string; children: Snippet; isWide?: boolean };
  let { open = $bindable(), title, children, isWide = false }: Props = $props();
  const id = $props.id();
  let dialog: HTMLDialogElement;

  $effect(() => {
    if (open && !dialog.open) {
      dialog.showModal();
      // Without this the first button, "close", would have the focus.
      (dialog.querySelector<HTMLElement>("[data-first]") ?? dialog).focus();
    }
    if (!open && dialog.open) dialog.close();
  });
</script>

<dialog class={["dialog", { wide: isWide }]} tabindex="-1" bind:this={dialog} aria-labelledby={id} onclose={() => (open = false)}>
  {#if open}
    <header class="dialog-header">
      <h2 class="dialog-title" {id}>{title}</h2>
      <button class="button quiet icon-only" aria-label={t("close")} type="button" onclick={() => (open = false)}><Icon name="close" /></button>
    </header>
    <div class="dialog-body">{@render children()}</div>
  {/if}
</dialog>
