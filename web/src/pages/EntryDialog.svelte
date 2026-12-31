<!-- A new entry of a server, or the port and the settings of one that is there. -->
<script lang="ts">
  import { untrack } from "svelte";
  import type { Entry, Offer, Server } from "../api.ts";
  import { call } from "../call.ts";
  import { clash, fleet, hasAlso, losersOf, rivalOf, siteAt } from "../fleet.svelte.ts";
  import Callout from "../parts/Callout.svelte";
  import Dialog from "../parts/Dialog.svelte";
  import Field from "../parts/Field.svelte";
  import FineField from "../parts/FineField.svelte";
  import Info from "../parts/Info.svelte";
  import Mark from "../parts/Mark.svelte";
  import Problems from "../parts/Problems.svelte";
  import Submit from "../parts/Submit.svelte";
  import { Task } from "../task.svelte.ts";
  import { t, words } from "../words.svelte.ts";

  let { server, entry, open = $bindable() }: { server: Server; entry?: Entry; open: boolean } = $props();
  const loading = new Task();
  const task = new Task();
  let offer = $state.raw<Offer>();
  let protocol = $state("");
  let port = $state("");
  let fields = $state<Record<string, string>>({});
  let isTried = $state(false);
  let xray = $state("");
  let isLinking = $state(false);
  const linkers = $derived(server.entries.filter((e) => fleet.protocol(e.protocol)?.links));

  const info = $derived(fleet.protocol(protocol));
  const names = $derived(Object.keys(info?.fields ?? {}).sort((a, b) => Number(info?.fields[a].advanced) - Number(info?.fields[b].advanced)));
  const main = $derived(names.filter((n) => !info?.fields[n].advanced));
  const fine = $derived(names.filter((n) => info?.fields[n].advanced));

  const titleOf = (e: Entry) => fleet.protocol(e.protocol)?.title ?? e.protocol;
  const badPort = $derived.by(() => {
    if (!(Number(port) >= 1 && Number(port) <= 65535)) return t("entry.badPort");
    return clashes.includes("port") ? t("entry.samePort") : "";
  });
  const near = $derived(server.entries.filter((e) => e !== entry && e.port === Number(port) && fleet.protocol(e.protocol)?.network === info?.network));
  const clashes = $derived(near.map((e) => clash(protocol, e.protocol, siteAt(protocol, fields), siteAt(e.protocol, e.fields))));
  const badSite = $derived(clashes.includes("site") ? t("entry.sameSite", { name: titleOf(near[clashes.indexOf("site")]) }) : "");
  const rival = $derived(hasAlso(protocol, fields) ? rivalOf(server, protocol, Number(port), entry) : undefined);
  const losers = $derived(losersOf(server, protocol, Number(port), entry));
  const portNote = $derived(rival ? t("entry.gives", { port, name: titleOf(rival) }) : losers.length ? t("entry.takes", { name: titleOf(losers[0]) }) : near.length ? t("entry.shares", { name: near.map(titleOf).join(", ") }) : "");
  const noSite = $derived("site" in fields && !fields.site.trim() ? t("entry.noSite") : "");

  function take(id: string) {
    protocol = id;
    port = String(offer?.ports[id]?.[0] ?? "");
    fields = Object.fromEntries(Object.entries(fleet.protocol(id)?.fields ?? {}).map(([name, f]) => [name, name === "site" ? (offer?.sites[0] ?? "") : f.default]));
  }

  // Only the opening counts: a fresh look at the server must not wipe what was typed.
  $effect(() => {
    if (open) untrack(begin);
  });

  function begin() {
    isTried = false;
    task.problems = [];
    if (entry) {
      [protocol, port, fields, xray, isLinking] = [entry.protocol, String(entry.port), { ...entry.fields }, entry.fine, entry.links];
      return;
    }
    offer = undefined;
    const used = server.entries.map((e) => e.protocol);
    const known = fleet.state?.protocols.map((p) => p.id) ?? [];
    take(["vless-xhttp", "amneziawg", ...known].find((id) => !used.includes(id)) ?? known[0]);
    // The form is there at once, the free ports and the site come into what is still empty.
    void loading.run(() => call("GET /servers/{id}/offer", { id: server.id })).then((done) => {
      if (!done) return;
      offer = done.value;
      port ||= String(offer.ports[protocol]?.[0] ?? "");
      if ("site" in fields) fields.site ||= offer.sites[0] ?? "";
    });
  }

  async function save(e: SubmitEvent) {
    e.preventDefault();
    isTried = true;
    if (badPort || noSite || badSite) return;
    const own = $state.snapshot(fields);
    const edit = { port: Number(port), fields: own, fine: xray === entry?.fine ? undefined : xray, links: isLinking === entry?.links ? undefined : isLinking };
    const done = await task.run(() => (entry ? call("PATCH /servers/{id}/entries/{entry}", { id: server.id, entry: entry.id, body: edit }) : call("POST /servers/{id}/entries", { id: server.id, body: { protocol, port: Number(port), fields: own } })));
    if (!done) return;
    open = false;
    await fleet.load();
    await fleet.look(server, true);
  }
</script>

{#snippet setting(name: string)}
  {const f = $derived(info?.fields[name])}
  <Field label={words.maybe(`fields.${name}.label`, name)} info={words.maybe(`fields.${name}.info`) || undefined} error={name === (fields.domain?.trim() ? "domain" : "site" in fields ? "site" : "server_name") ? badSite || (isTried ? noSite : "") : ""}>
    {#snippet children(field)}
      {#if f?.type === "choice"}
        <select class="input select" {...field} bind:value={fields[name]}>{#each f.options as o (o)}<option value={o}>{words.maybe(`fields.${name}.${o}`, o)}</option>{/each}</select>
      {:else if f?.type === "flag"}
        <input class="check" type="checkbox" {...field} bind:checked={() => fields[name] === "true", (on) => (fields[name] = String(on))} />
      {:else}
        <input class="input mono" autocapitalize="off" autocomplete="off" spellcheck="false" placeholder={words.maybe(`fields.${name}.example`)} {...field} bind:value={fields[name]} />
      {/if}
    {/snippet}
  </Field>
{/snippet}

<Dialog bind:open title={entry ? (info?.title ?? "") : t("entry.add")} isWide>
  <Problems list={loading.problems} />
  {#if info}
    <form class="form" onsubmit={save} novalidate>
      {#if !entry}
        <div class="kinds" role="radiogroup" aria-label={t("entry.protocol")}>
          {#each fleet.state?.protocols ?? [] as p (p.id)}
            <button class="kind" type="button" role="radio" aria-checked={p.id === protocol} onclick={() => take(p.id)}><Mark protocol={p.id} /><span class="row-main"><span class="row-title">{p.title}</span><span class="row-note">{words.maybe(`protocols.${p.id}`)}</span></span></button>
          {/each}
        </div>
      {/if}
      <div class={["form-columns", { alone: !fine.length && !entry }]}>
        <div class="form">
          <Field label={t("entry.portOf", { network: info.network.toUpperCase() })} hint={portNote} error={isTried ? badPort : ""}>
            {#snippet children(field)}<input class="input port mono" inputmode="numeric" maxlength="5" placeholder={loading.busy ? "…" : ""} aria-busy={loading.busy} {...field} bind:value={port} />{/snippet}
          </Field>
          {#each main as name (name)}{@render setting(name)}{/each}
          {#if entry && info.links && linkers.length > 1}<label class="check-line"><input class="check" type="checkbox" bind:checked={isLinking} /><span>{t("entry.links")} <Info text={t("entry.linksAbout")} /></span></label>{/if}
        </div>
        {#if fine.length || entry}
          <div class="form form-side">
            <h3 class="form-title">{t("entry.fine")}</h3>
            {#each fine as name (name)}{@render setting(name)}{/each}
            {#if entry && !info.tellsList}<FineField bind:value={xray} kind="entry" />{/if}
          </div>
        {/if}
      </div>
      {#if entry}<Callout level="warning">{t("entry.newLinks")}</Callout>{/if}
      <Problems list={task.problems} />
      <Submit {task} text={entry ? t("save") : t("add")} oncancel={() => (open = false)} />
    </form>
  {/if}
</Dialog>
