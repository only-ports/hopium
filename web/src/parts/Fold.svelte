<!-- More of something, behind one line. -->
<script lang="ts">
  import type { Snippet } from "svelte";
  import { unfold } from "../motion.ts";
  import Icon from "./Icon.svelte";

  let { title, isOpen = $bindable(false), children }: { title: string; isOpen?: boolean; children: Snippet } = $props();
  const id = $props.id();
</script>

<div class="fold">
  <button class="fold-button" type="button" aria-expanded={isOpen} aria-controls={id} onclick={() => (isOpen = !isOpen)}><Icon name="chevron" />{title}</button>
  {#if isOpen}<div {id} transition:unfold>{@render children()}</div>{/if}
</div>
