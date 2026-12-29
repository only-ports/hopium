<script lang="ts">
  import type { Profile } from "../api.ts";
  import { accessOf } from "../fleet.svelte.ts";
  import Icon from "../parts/Icon.svelte";
  import Status from "../parts/Status.svelte";
  import { amount } from "../units.ts";
  import { t, words } from "../words.svelte.ts";

  let { people }: { people: Profile[] } = $props();
  const aboutOf = (p: Profile) =>
    [p.until && t("access.until", { date: words.day(p.until) }), p.limit ? t("limit.used", { used: amount(p.used), limit: amount(p.limit) }) : p.used && t("limit.month_used", { used: amount(p.used) })].filter(Boolean).join(", ");
</script>

<ul class="rows">
  {#each people as profile (profile.id)}
    <li>
      <a class="row" href="/access/{profile.id}">
        <span class="row-main"><span class="row-title">{profile.name}</span>{#if aboutOf(profile)}<span class="row-note">{aboutOf(profile)}</span>{/if}</span>
        <Status health={accessOf(profile)} />
        <Icon name="right" />
      </a>
    </li>
  {/each}
</ul>
