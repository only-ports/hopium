<!-- What the pages before the login have in common. -->
<script lang="ts">
  import type { Snippet } from "svelte";
  import Brand from "../parts/Brand.svelte";
  import Callout from "../parts/Callout.svelte";
  import LanguageSelect from "../parts/LanguageSelect.svelte";
  import ThemeButton from "../parts/ThemeButton.svelte";
  import { session } from "../session.svelte.ts";
  import { t } from "../words.svelte.ts";

  let { title, about, children }: { title: string; about?: string; children: Snippet } = $props();
  /** Codes depend on the time, half a minute is already too much. */
  const isClockWrong = $derived(Math.abs(session.ahead) > 30 && !session.trouble);
</script>

<svelte:head><title>{title} · Hopium</title></svelte:head>

<div class="door">
  <header class="door-top">
    <Brand />
    <LanguageSelect />
    <ThemeButton />
  </header>
  <main class="door-body">
    <header class="door-head">
      <h1 class="door-title" tabindex="-1">{title}</h1>
      {#if about}<p class="muted">{about}</p>{/if}
    </header>
    {#if session.now?.demo}<Callout>{t("demo.door")}</Callout>{/if}
    {#if isClockWrong}<Callout level="warning">{t("door.clock", { count: Math.abs(session.ahead) })}</Callout>{/if}
    {@render children()}
  </main>
</div>
