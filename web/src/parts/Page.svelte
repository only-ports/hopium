<!-- A page: a bar with its name, its state and what can be done, and the page itself. The bar is as high on every page. -->
<script lang="ts">
  import type { Snippet } from "svelte";
  import { t } from "../words.svelte.ts";
  import Actions from "./Actions.svelte";
  import Icon from "./Icon.svelte";
  import type { MenuItem } from "./Menu.svelte";

  type Props = {
    title: string;
    back?: { label: string; href: string };
    status?: Snippet;
    actions?: Snippet;
    children: Snippet;
    isNarrow?: boolean;
    onrename?: () => void;
    /** What is done rarely, and what can not be put back. */
    more?: MenuItem[];
  };
  let { title, back, status, actions, children, isNarrow = false, onrename, more = [] }: Props = $props();
</script>

<svelte:head><title>{title} · Hopium</title></svelte:head>

<header class="page-header">
  <div class="page-heading">
    {#if back}<a class="crumb" href={back.href} aria-label={back.label}><Icon name="left" />{back.label}</a>{/if}
    <h1 class="page-title" tabindex="-1" {title} {@attach (e: HTMLElement) => e.focus({ preventScroll: true })}>{title}</h1>
    {#if onrename}<button class="button quiet icon-only" type="button" aria-label={t("rename")} title={t("rename")} onclick={onrename}><Icon name="edit" size={14} /></button>{/if}
    {#if status}{@render status()}{/if}
  </div>
  {#if actions || more.length}<div class="actions">{#if actions}{@render actions()}{/if}<Actions name={title} items={more} isBar /></div>{/if}
</header>
<div class={["page-body", "page", { narrow: isNarrow }]}>{@render children()}</div>
