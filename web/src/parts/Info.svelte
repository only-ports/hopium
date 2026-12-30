<!-- A question mark. What not everybody has to read is behind it. -->
<script lang="ts">
  import { t } from "../words.svelte.ts";
  import Icon from "./Icon.svelte";

  let { text }: { text: string } = $props();
  const id = $props.id();
  let button: HTMLButtonElement;
  let box: HTMLElement;
  let isOpen = $state(false);

  /** Under the question mark, or above it where there is no room. */
  function place(e: ToggleEvent) {
    isOpen = e.newState === "open";
    if (!isOpen) return;
    const at = button.getBoundingClientRect();
    const { width, height } = box.getBoundingClientRect();
    box.style.left = `${Math.max(12, Math.min(innerWidth - width - 12, at.left + at.width / 2 - width / 2))}px`;
    box.style.top = `${at.bottom + height + 18 > innerHeight ? at.top - height - 6 : at.bottom + 6}px`;
  }
</script>

<button class="info-button" type="button" bind:this={button} popovertarget={id} aria-label={t("explain")} aria-expanded={isOpen}><Icon name="help" size={15} /></button>
<span class="info-text" popover="auto" {id} bind:this={box} ontoggle={place}>{text}</span>
