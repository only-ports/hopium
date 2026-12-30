<!-- A label, a field and a line under it: <Field label="Name">{#snippet children(field)}<input class="input" {...field} bind:value />{/snippet}</Field>
     `hint` is only for what is needed to fill the field in, everything else is `info`. -->
<script lang="ts">
  import type { Snippet } from "svelte";
  import Icon from "./Icon.svelte";
  import Info from "./Info.svelte";

  type Of = { id: string; "aria-describedby": string | undefined; "aria-invalid": boolean };
  type Props = { label: string; hint?: string; info?: string; error?: string; children: Snippet<[Of]> };
  let { label, hint, info, error, children }: Props = $props();
  const id = $props.id();
  const about = $derived(error || hint ? `${id}-about` : undefined);
</script>

<div class="field">
  <span class="label-line"><label class="field-label" for={id}>{label}</label>{#if info}<Info text={info} />{/if}</span>
  {@render children({ id, "aria-describedby": about, "aria-invalid": !!error })}
  {#if error}<p class="field-error" id={about}><Icon name="error" />{error}</p>{:else if hint}<p class="field-hint" id={about}>{hint}</p>{/if}
</div>
