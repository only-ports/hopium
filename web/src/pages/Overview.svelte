<!-- What needs attention, then everything at a glance. -->
<script lang="ts">
  import type { Server, Traffic as Counted } from "../api.ts";
  import { call } from "../call.ts";
  import { fleet, healthOf, isBad, isBlocking, isWaiting } from "../fleet.svelte.ts";
  import Network from "../overview/Network.svelte";
  import Traffic from "../overview/Traffic.svelte";
  import Icon from "../parts/Icon.svelte";
  import Page from "../parts/Page.svelte";
  import Section from "../parts/Section.svelte";
  import { session } from "../session.svelte.ts";
  import { t, words } from "../words.svelte.ts";
  import NoServers from "./NoServers.svelte";
  import PhoneNotice from "./PhoneNotice.svelte";
  import ServerRows from "./ServerRows.svelte";

  const ill = $derived(fleet.servers.filter((s) => ["warning", "danger"].includes(healthOf(s).level)));
  /** The first thing to do about a server. */
  function reasonOf({ job, look, entries }: Server): string {
    const p = (job?.state === "failed" ? job.problems[0] : undefined) ?? look?.problems[0] ?? look?.advice.find((a) => a.code === "advice-firewall" || isBlocking(a));
    if (p) return words.problem(p);
    if (look?.state === "empty") return t("server.empty");
    const bad = entries.filter(isBad);
    if (bad.length) return t("blocked.about", { list: bad.map((e) => fleet.protocol(e.protocol)?.title).join(", ") });
    return isWaiting(look) ? t("server.changes", { count: look!.plan!.changes.length }) : "";
  }

  let days = $state(30);
  let traffic = $state.raw<Counted>();
  $effect(() => {
    const asked = days;
    void fleet.state;
    // The last choice counts, whatever answer comes last. Without an answer the old numbers stay.
    call("GET /traffic", { query: { days: String(asked) } }).then((now) => asked === days && (traffic = now), () => undefined);
  });

  /** A copy that is too old is worth a line, but only for somebody who has set the copies up. */
  const isBackupOld = $derived(!!fleet.state?.backup && Date.now() / 1000 + session.ahead - fleet.state.backup > 2 * 86400);

  /** Until somebody has connected for the first time, the first run is not over. */
  const isNobodyIn = $derived(!fleet.profiles.some((p) => p.connected) && fleet.servers.some((s) => healthOf(s).level === "good"));
</script>

<Page title={t("overview.title")}>
  {#if !fleet.servers.length}
    <NoServers />
  {:else}
    {#if isNobodyIn}<PhoneNotice />{/if}
    {#if ill.length || isBackupOld}
      <Section title={t("overview.attention")} isFlush>
        <ul class="rows">
          {#each ill as server (server.id)}
            <li><a class="row" href="/servers/{server.id}"><span class="row-main"><span class="row-title">{server.name}</span><span class="row-note">{reasonOf(server)}</span></span><Icon name="right" /></a></li>
          {/each}
          {#if isBackupOld}<li><a class="row" href="/settings"><span class="row-main row-title">{t("backups.old")}</span><Icon name="right" /></a></li>{/if}
        </ul>
      </Section>
    {/if}
    {#if !isNobodyIn}<Traffic {traffic} {days} onchange={(d) => (days = d)} />{/if}
    {#if fleet.servers.length > 1}<Network {traffic} />{/if}
    <Section title={t("servers.title")} isFlush><ServerRows /></Section>
  {/if}
</Page>
