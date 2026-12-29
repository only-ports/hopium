<!-- The header of a page: the way to it, its name, its state and what can be done. -->
<script lang="ts">
  import type { Snippet } from "svelte";
  import Icon from "./Icon.svelte";

  type Props = { title: string; back?: { label: string; href: string }; status?: Snippet; actions?: Snippet; children: Snippet; isNarrow?: boolean };
  let { title, back, status, actions, children, isNarrow = false }: Props = $props();
</script>

<svelte:head><title>{title} · Hopium</title></svelte:head>

<header class="page-header">
  <div class="page-heading">
    {#if back}<a class="crumb" href={back.href}><Icon name="left" />{back.label}</a>{/if}
    <h1 class="page-title" tabindex="-1" {@attach (e: HTMLElement) => e.focus({ preventScroll: true })}>{title}</h1>
    {#if status}{@render status()}{/if}
  </div>
  {#if actions}<div class="actions">{@render actions()}</div>{/if}
</header>
<div class={["page-body", { narrow: isNarrow }]}>{@render children()}</div>
