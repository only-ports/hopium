<!-- The servers with their state, for the overview and for the list. -->
<script lang="ts">
  import { fleet, healthOf } from "../fleet.svelte.ts";
  import Icon from "../parts/Icon.svelte";
  import Status from "../parts/Status.svelte";

  fleet.lookAtAll();
</script>

<ul class="rows">
  {#each fleet.servers as server (server.id)}
    <li>
      <a class="row" href="/servers/{server.id}">
        <span class="row-main"><span class="row-title">{server.name}</span><span class="row-note">{server.address}</span></span>
        <span class="row-tags">{#each server.entries as entry (entry.id)}<span class="tag">{fleet.protocol(entry.protocol)?.title ?? entry.protocol}</span>{/each}</span>
        <Status health={healthOf(server, fleet.looking[server.id])} />
        <Icon name="right" />
      </a>
    </li>
  {/each}
</ul>
