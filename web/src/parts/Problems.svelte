<!-- What the panel has said no with. The space for it is always there, so that a screen reader tells about it. -->
<script lang="ts">
  import type { Problem } from "../api.ts";
  import { words } from "../words.svelte.ts";
  import Callout from "./Callout.svelte";

  let { list, level = "danger" }: { list: Problem[]; level?: "warning" | "danger" } = $props();
</script>

<div class="problems" role="alert">
  {#if list.length}
    <Callout {level}>{#each list as problem, i (i)}<p>{words.problem(problem)}</p>{/each}</Callout>
  {/if}
</div>
