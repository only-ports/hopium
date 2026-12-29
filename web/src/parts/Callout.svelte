<!-- Something to know before going on. -->
<script lang="ts">
  import type { Snippet } from "svelte";
  import Icon from "./Icon.svelte";

  let { level = "info", children }: { level?: "info" | "warning" | "danger"; children: Snippet } = $props();
</script>

<div class="callout {level}"><Icon name={level === "danger" ? "error" : level} size={18} /><div class="callout-text">{@render children()}</div></div>
