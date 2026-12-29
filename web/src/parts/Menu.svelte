<!-- Actions behind three dots. The arrows and Escape work as in every menu. -->
<script lang="ts" module>
  import type { IconName } from "./icons.ts";
  export type MenuItem = { label: string; icon: IconName; run: () => void; isDanger?: boolean };
</script>

<script lang="ts">
  import Icon from "./Icon.svelte";

  let { label, items }: { label: string; items: MenuItem[] } = $props();
  const id = $props.id();
  let isOpen = $state(false);
  let box: HTMLElement;
  let isUp = $state(false);

  function toggle() {
    isUp = box.getBoundingClientRect().bottom + 48 + items.length * 40 > innerHeight;
    isOpen = !isOpen;
    if (isOpen) requestAnimationFrame(() => box.querySelector<HTMLElement>("[role=menuitem]")?.focus());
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

<svelte:document onpointerdown={(e) => !box.contains(e.target as Node) && close(false)} />

<!-- svelte-ignore a11y_no_static_element_interactions -->
<div class="menu" bind:this={box} onkeydown={press} onfocusout={(e) => e.relatedTarget && !box.contains(e.relatedTarget as Node) && close(false)}>
  <button class="button quiet icon-only" type="button" aria-label={label} title={label} aria-haspopup="menu" aria-expanded={isOpen} aria-controls={id} onclick={toggle}><Icon name="dots" /></button>
  {#if isOpen}
    <div class={["menu-list", { up: isUp }]} role="menu" {id} aria-label={label}>
      {#each items as item (item.label)}
        <button class={["menu-item", { danger: item.isDanger }]} type="button" role="menuitem" tabindex="-1" onclick={() => { close(); item.run(); }}><Icon name={item.icon} />{item.label}</button>
      {/each}
    </div>
  {/if}
</div>
