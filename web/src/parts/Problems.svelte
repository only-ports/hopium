<!-- What the panel has said no with: one line, and what to check when it is not clear. The space for it is always there, so
     that a screen reader tells about it. -->
<script lang="ts">
  import type { Problem } from "../api.ts";
  import { words } from "../words.svelte.ts";
  import Callout from "./Callout.svelte";

  let { list, level = "danger" }: { list: Problem[]; level?: "warning" | "danger" } = $props();
</script>

<div class="problems" role="alert">
  {#if list.length}
    <Callout {level}>
      {#each list as problem, i (i)}
        {const checks = $derived(words.checks(problem))}
        <p>{words.problem(problem)}</p>
        {#if checks.length}<ul class="help-list small">{#each checks as c (c)}<li>{c}</li>{/each}</ul>{/if}
      {/each}
    </Callout>
  {/if}
</div>
