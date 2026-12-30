<!-- A state in words. A trouble has an icon instead of the dot: the color never tells it alone. -->
<script lang="ts">
  import type { Health } from "../fleet.svelte.ts";
  import { t, type Values } from "../words.svelte.ts";
  import Icon from "./Icon.svelte";

  let { health, values, title }: { health: Health; values?: Values; title?: string } = $props();
</script>

<span class="status {health.level}" {title}>{#if health.level === "warning" || health.level === "danger"}<Icon name={health.level === "danger" ? "error" : "warning"} size={14} />{:else}<span class="dot"></span>{/if}{t(health.text, values)}</span>
