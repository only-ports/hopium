<!-- One step of a page: a finished one is a line, the current one is open, the next ones are only seen. -->
<script lang="ts">
  import type { Snippet } from "svelte";
  import { time, unfold } from "../motion.ts";
  import Icon from "../parts/Icon.svelte";
  import { t } from "../words.svelte.ts";

  type Props = { number: number; now: number; title: string; summary?: string[]; onedit?: () => void; children: Snippet };
  let { number, now, title, summary, onedit, children }: Props = $props();
  const stage = $derived(number < now ? "done" : number === now ? "now" : "later");
  let heading: HTMLElement;
  let isFresh = true;

  // The button that was pressed goes away with its step: the focus goes to the one that opens.
  $effect(() => {
    if (stage === "now" && !isFresh) heading.focus();
    isFresh = false;
  });
</script>

<li class={["step", stage]} aria-current={stage === "now" ? "step" : undefined}>
  <header class="step-header">
    <span class="step-mark">{#if stage === "done"}<Icon name="check" size={14} />{:else}{number}{/if}</span>
    <h2 class="block-title" tabindex="-1" bind:this={heading}>{title}</h2>
    {#if stage === "done"}
      <p class="step-summary">{#each summary ?? [] as x (x)}<span class="chip">{x}</span>{/each}</p>
      {#if onedit}<button class="button quiet icon-only" type="button" aria-label="{t('edit')}: {title}" title={t("edit")} onclick={onedit}><Icon name="edit" /></button>{/if}
    {/if}
  </header>
  {#if stage === "now"}<div transition:unfold={{ duration: time(260) }}><div class="step-body">{@render children()}</div></div>{/if}
</li>
