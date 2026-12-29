<!-- Some of a few things, each with a tick. -->
<script lang="ts">
  type Props = { label: string; options: { id: string; name: string; note?: string }[]; chosen: string[]; onchange?: (chosen: string[]) => void };
  let { label, options, chosen = $bindable(), onchange }: Props = $props();

  function pick(id: string, isOn: boolean) {
    // The order of the options stays: apps show routes in it.
    chosen = options.map((o) => o.id).filter((o) => (o === id ? isOn : chosen.includes(o)));
    onchange?.(chosen);
  }
</script>

<fieldset class="field picks-field">
  <legend class="field-label">{label}</legend>
  {#each options as o (o.id)}
    <label class="check-line"><input class="check" type="checkbox" checked={chosen.includes(o.id)} onchange={(e) => pick(o.id, e.currentTarget.checked)} /><span>{o.name}{#if o.note}<span class="muted small">{o.note}</span>{/if}</span></label>
  {/each}
</fieldset>
