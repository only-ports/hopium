<!-- A label, a field and a line under it: <Field label="Name">{#snippet children(field)}<input class="input" {...field} bind:value />{/snippet}</Field> -->
<script lang="ts">
  import type { Snippet } from "svelte";
  import Icon from "./Icon.svelte";

  type Of = { id: string; "aria-describedby": string | undefined; "aria-invalid": boolean };
  type Props = { label: string; hint?: string; error?: string; children: Snippet<[Of]> };
  let { label, hint, error, children }: Props = $props();
  const id = $props.id();
  const about = $derived(error || hint ? `${id}-about` : undefined);
</script>

<div class="field">
  <label class="field-label" for={id}>{label}</label>
  {@render children({ id, "aria-describedby": about, "aria-invalid": !!error })}
  {#if error}<p class="field-error" id={about}><Icon name="error" />{error}</p>{:else if hint}<p class="field-hint" id={about}>{hint}</p>{/if}
</div>
