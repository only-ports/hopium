<!-- The servers of a route in a line, from a client to the internet. -->
<script lang="ts">
  import type { Route } from "../api.ts";
  import { nameOf } from "../routes/target.ts";
  import Icon from "./Icon.svelte";

  let { route }: { route: Pick<Route, "places"> } = $props();
</script>

<span class="way"><Icon name="devices" size={14} />{#each route.places as place, i (i)}<Icon name="right" size={12} /><span class="chip">{place.map(nameOf).join(" / ")}</span>{/each}<Icon name="right" size={12} /><Icon name="globe" size={14} /></span>
