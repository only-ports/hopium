<script lang="ts">
  import { theme } from "../theme.svelte.ts";
  import { t } from "../words.svelte.ts";
  import Icon from "./Icon.svelte";

  const isDark = $derived(theme.name === "dark");
</script>

<button class="button quiet icon-only" type="button" role="switch" aria-checked={isDark} aria-label={t("dark")} title={t("dark")} onclick={() => theme.choose(isDark ? "light" : "dark")}><Icon name={isDark ? "moon" : "sun"} size={18} /></button>
