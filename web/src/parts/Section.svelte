<!-- A block of a page: a frame with a ruled header. `isFlush` is for lists that go from edge to edge. -->
<script lang="ts">
  import type { Snippet } from "svelte";

  type Props = { title: string; actions?: Snippet; children: Snippet; isFlush?: boolean };
  let { title, actions, children, isFlush = false }: Props = $props();
  const id = $props.id();
</script>

<section class={["block", { flush: isFlush }]} aria-labelledby={id}>
  <header class="block-header">
    <h2 class="block-title" {id}>{title}</h2>
    {#if actions}<div class="actions">{@render actions()}</div>{/if}
  </header>
  <div class="block-body">{@render children()}</div>
</section>
