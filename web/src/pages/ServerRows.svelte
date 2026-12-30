<!-- The servers with their state, for the overview and for the list. -->
<script lang="ts">
  import { fleet, healthOf } from "../fleet.svelte.ts";
  import Icon from "../parts/Icon.svelte";
  import Mark from "../parts/Mark.svelte";
  import Status from "../parts/Status.svelte";

  fleet.lookAtAll();
</script>

<ul class="rows">
  {#each fleet.servers as server (server.id)}
    <li>
      <a class="row" href="/servers/{server.id}">
        <Mark icon="nodes" />
        <span class="row-main"><span class="row-title">{server.name}</span><span class="row-note mono">{server.address}</span></span>
        <span class="marks">{#each server.entries as entry (entry.id)}<Mark protocol={entry.protocol} isSmall title={fleet.protocol(entry.protocol)?.title ?? entry.protocol} />{/each}</span>
        <Status health={healthOf(server, fleet.looking[server.id])} />
        <Icon name="right" />
      </a>
    </li>
  {/each}
</ul>
