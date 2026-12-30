<!-- What can be done with one thing. Few actions are in plain sight, many wait behind three dots. -->
<script lang="ts">
  import Icon from "./Icon.svelte";
  import Menu, { type MenuItem } from "./Menu.svelte";

  type Props = { name: string; items: MenuItem[]; /** In the bar of a page they are buttons with words. */ isBar?: boolean; most?: number; isOff?: boolean };
  let { name, items, isBar = false, most = 2, isOff = false }: Props = $props();
</script>

{#if items.length > most}
  <Menu {name} {items} isFramed={isBar} {isOff} />
{:else if items.length}
  <div class={["row-actions", { bar: isBar }]}>
    {#each items as item (item.label)}
      <button class={["button", isBar ? "secondary" : "quiet icon-only", { danger: item.isDanger }]} type="button" aria-label="{item.label}: {name}" title={item.label} disabled={isOff || item.isOff} onclick={item.run}><Icon name={item.icon} />{#if isBar}<span class="button-text">{item.label}</span>{/if}</button>
    {/each}
  </div>
{/if}
