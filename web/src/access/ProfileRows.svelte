<script lang="ts">
  import type { Profile } from "../api.ts";
  import { accessOf } from "../fleet.svelte.ts";
  import { kept } from "../kept.svelte.ts";
  import Icon from "../parts/Icon.svelte";
  import Mark from "../parts/Mark.svelte";
  import Status from "../parts/Status.svelte";
  import Usage from "../parts/Usage.svelte";
  import { t, words } from "../words.svelte.ts";

  let { people }: { people: Profile[] } = $props();
</script>

<ul class="rows">
  {#each people as profile (profile.id)}
    <li>
      <a class="row" href="/access/{profile.id}" onpointerenter={() => kept.expect(profile.id)}>
        <Mark icon="user" />
        <span class="row-main"><span class="row-title">{profile.name}</span>{#if profile.until}<span class="row-note">{t("access.until", { date: words.day(profile.until) })}</span>{/if}</span>
        {#if profile.limit || profile.used}<span class="row-usage"><Usage used={profile.used} limit={profile.limit} isShort /></span>{/if}
        {#if profile.taken.some((x) => !x.fresh)}<span class="chip warning">{t("access.staleShort")}</span>{/if}
        <Status health={accessOf(profile)} />
        <Icon name="right" />
      </a>
    </li>
  {/each}
</ul>
