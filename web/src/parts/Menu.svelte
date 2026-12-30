<!-- Actions behind three dots. The list lies above the whole page, so no block cuts it off. The arrows and Escape work as in every menu. -->
<script lang="ts" module>
  import type { IconName } from "./icons.ts";
  export type MenuItem = { label: string; icon: IconName; run: () => void; isDanger?: boolean; isOff?: boolean };
</script>

<script lang="ts">
  import { t } from "../words.svelte.ts";
  import Icon from "./Icon.svelte";

  let { name, items, isFramed = false, isOff = false }: { name: string; items: MenuItem[]; isFramed?: boolean; isOff?: boolean } = $props();
  const label = $derived(t("more", { name }));
  const id = $props.id();
  let isOpen = $state(false);
  let box: HTMLElement;

  function toggle() {
    isOpen = !isOpen;
  }
  /** Under the button, or over it when there is no room. */
  function place(list: HTMLElement) {
    list.showPopover();
    const button = box.getBoundingClientRect();
    const { width, height } = list.getBoundingClientRect();
    const isUp = button.bottom + 4 + height > innerHeight - 8 && button.top - 4 - height > 0;
    const left = getComputedStyle(box).direction === "rtl" ? button.left : button.right - width;
    list.style.top = `${isUp ? button.top - 4 - height : button.bottom + 4}px`;
    list.style.left = `${Math.max(8, Math.min(left, document.documentElement.clientWidth - width - 8))}px`;
    list.querySelector<HTMLElement>("[role=menuitem]")?.focus({ preventScroll: true });
  }
  function close(isBack = true) {
    if (!isOpen) return;
    isOpen = false;
    if (isBack) box.querySelector<HTMLElement>("button")?.focus();
  }
  function press(e: KeyboardEvent) {
    if (!isOpen) return;
    const list = [...box.querySelectorAll<HTMLElement>("[role=menuitem]")];
    const at = list.indexOf(document.activeElement as HTMLElement);
    if (e.key === "Escape") {
      e.stopPropagation();
      close();
    } else if (e.key === "ArrowDown") list[(at + 1) % list.length].focus();
    else if (e.key === "ArrowUp") list[(at - 1 + list.length) % list.length].focus();
    else return;
    e.preventDefault();
  }
</script>

<svelte:window onresize={() => close(false)} />
<svelte:document onscrollcapture={() => close(false)} onpointerdown={(e) => !box.contains(e.target as Node) && close(false)} />

<!-- svelte-ignore a11y_no_static_element_interactions -->
<div class="menu" bind:this={box} onkeydown={press} onfocusout={(e) => e.relatedTarget && !box.contains(e.relatedTarget as Node) && close(false)}>
  <button class={["button icon-only", isFramed ? "secondary" : "quiet"]} type="button" aria-label={label} title={label} aria-haspopup="menu" aria-expanded={isOpen} aria-controls={isOpen ? id : undefined} disabled={isOff} onclick={toggle}><Icon name="dots" /></button>
  {#if isOpen}
    <div class="menu-list" popover="manual" role="menu" {id} aria-label={label} {@attach place}>
      {#each items as item (item.label)}
        <button class={["menu-item", { danger: item.isDanger }]} type="button" role="menuitem" tabindex="-1" disabled={item.isOff} onclick={() => { close(); item.run(); }}><Icon name={item.icon} />{item.label}</button>
      {/each}
    </div>
  {/if}
</div>
