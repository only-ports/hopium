<!-- A block of a page. `isFlush` is for lists that go from edge to edge, `note` tells under them what they are for. -->
<script lang="ts">
  import type { Snippet } from "svelte";
  import Icon from "./Icon.svelte";
  import type { IconName } from "./icons.ts";
  import Info from "./Info.svelte";

  type Props = { title: string; icon?: IconName; count?: number; info?: string; note?: string; actions?: Snippet; children: Snippet; isFlush?: boolean };
  let { title, icon, count, info, note, actions, children, isFlush = false }: Props = $props();
  const id = $props.id();
</script>

<section class={["block", { flush: isFlush }]} aria-labelledby={id}>
  <header class="block-header">
    <div class="block-head">{#if icon}<Icon name={icon} size={18} />{/if}<h2 class="block-title" {id}>{title}</h2>{#if count !== undefined}<span class="count">{count}</span>{/if}{#if info}<Info text={info} />{/if}</div>
    {#if actions}<div class="actions">{@render actions()}</div>{/if}
  </header>
  <div class="block-body">{@render children()}</div>
  {#if note}<p class="block-note">{note}</p>{/if}
</section>
