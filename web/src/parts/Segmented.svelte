<!-- One of a few, seen all at once. -->
<script lang="ts" generics="T extends string">
  let { label, options, value, onchange }: { label: string; options: { value: T; label: string }[]; value: T; onchange: (value: T) => void } = $props();
</script>

<div class="picker" role="group" aria-label={label}>
  {#each options as o (o.value)}
    <button class="picker-item" type="button" aria-pressed={o.value === value} onclick={() => onchange(o.value)}>{o.label}</button>
  {/each}
</div>
