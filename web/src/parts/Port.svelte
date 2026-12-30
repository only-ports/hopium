<!-- A port and the networks it is open in: 443 TCP UDP. -->
<script lang="ts">
  let { port, networks }: { port: number; networks: string[] } = $props();
</script>

<span class="port-chip"><b>{port}</b>{#each networks as n (n)}<span>{n.toUpperCase()}</span>{/each}</span>
