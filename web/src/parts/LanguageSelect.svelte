<script lang="ts">
  import { languages, t, words, type Language } from "../words.svelte.ts";

  let { id, onchange }: { id?: string; onchange?: (language: Language) => void } = $props();

  function choose(language: Language) {
    words.choose(language);
    onchange?.(language);
  }
</script>

<select class="input select" {id} aria-label={id ? undefined : t("language")} bind:value={() => words.language, choose}>
  {#each Object.entries(languages) as [code, name] (code)}<option value={code} lang={code}>{name}</option>{/each}
</select>
