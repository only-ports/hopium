<!-- What needs attention, then everything at a glance. -->
<script lang="ts">
  import type { Server } from "../api.ts";
  import { accessOf, fleet, healthOf, isBlocking, isWaiting } from "../fleet.svelte.ts";
  import Icon from "../parts/Icon.svelte";
  import Page from "../parts/Page.svelte";
  import Section from "../parts/Section.svelte";
  import Status from "../parts/Status.svelte";
  import { t, words } from "../words.svelte.ts";
  import NoServers from "./NoServers.svelte";
  import PhoneNotice from "./PhoneNotice.svelte";
  import ServerRows from "./ServerRows.svelte";

  const ill = $derived(fleet.servers.filter((s) => ["warning", "danger"].includes(healthOf(s).level)));
  /** The first thing to do about a server. */
  function reasonOf({ job, look }: Server): string {
    const p = (job?.state === "failed" ? job.problems[0] : undefined) ?? look?.problems[0] ?? look?.advice.find((a) => a.code === "advice-firewall" || isBlocking(a));
    if (p) return words.problem(p);
    if (look?.state === "empty") return t("server.empty");
    return isWaiting(look) ? t("server.changes", { count: look!.plan!.changes.length }) : "";
  }

  /** Until somebody has connected for the first time, the first run is not over. */
  const isNobodyIn = $derived(!fleet.profiles.some((p) => p.used) && fleet.servers.some((s) => healthOf(s).level === "good"));
</script>

<Page title={t("overview.title")}>
  {#if !fleet.servers.length}
    <NoServers />
  {:else}
    {#if isNobodyIn}<PhoneNotice />{/if}
    {#if ill.length}
      <Section title={t("overview.attention")} isFlush>
        <ul class="rows">
          {#each ill as server (server.id)}
            <li><a class="row" href="/servers/{server.id}"><span class="row-main"><span class="row-title">{server.name}</span><span class="row-note">{reasonOf(server)}</span></span><Icon name="right" /></a></li>
          {/each}
        </ul>
      </Section>
    {/if}
    <Section title={t("servers.title")} isFlush><ServerRows /></Section>
    {#if fleet.profiles.length}
      <Section title={t("access.title")} isFlush>
        <ul class="rows">
          {#each fleet.profiles as profile (profile.id)}
            <li><a class="row" href="/access/{profile.id}"><span class="row-main"><span class="row-title">{profile.name}</span></span><Status health={accessOf(profile)} /><Icon name="right" /></a></li>
          {/each}
        </ul>
      </Section>
    {/if}
  {/if}
</Page>
