<!-- Asked before something that can not be put back: a code from the app, or the password without one. Whoever comes
     through a proxy that checks the login is asked for nothing. -->
<script lang="ts">
  import { session } from "../session.svelte.ts";
  import { t } from "../words.svelte.ts";
  import Field from "./Field.svelte";

  let { value = $bindable(), isFirst = false }: { value: string; isFirst?: boolean } = $props();
  const proof = $derived(session.now?.proof);
</script>

{#if proof === "code"}
  <Field label={t("code.label")}>{#snippet children(field)}<input class="input mono code" autocomplete="one-time-code" data-first={isFirst || undefined} {...field} bind:value />{/snippet}</Field>
{:else if proof === "password"}
  <Field label={t("password.yours")}>{#snippet children(field)}<input class="input" type="password" autocomplete="current-password" data-first={isFirst || undefined} {...field} bind:value />{/snippet}</Field>
{/if}
