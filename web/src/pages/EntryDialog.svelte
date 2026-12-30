<!-- A new entry of a server, or the port and the settings of one that is there. -->
<script lang="ts">
  import { untrack } from "svelte";
  import type { Entry, Offer, Server } from "../api.ts";
  import { call } from "../call.ts";
  import { fleet, hasAlso, losersOf, rivalOf } from "../fleet.svelte.ts";
  import Callout from "../parts/Callout.svelte";
  import Dialog from "../parts/Dialog.svelte";
  import Field from "../parts/Field.svelte";
  import FineField from "../parts/FineField.svelte";
  import Icon from "../parts/Icon.svelte";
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

  const badPort = $derived.by(() => {
    if (!(Number(port) >= 1 && Number(port) <= 65535)) return t("entry.badPort");
    const isTaken = server.entries.some((e) => e !== entry && e.port === Number(port) && fleet.protocol(e.protocol)?.network === info?.network);
    return isTaken ? t("entry.samePort") : "";
  });
  const rival = $derived(hasAlso(protocol, fields) ? rivalOf(server, protocol, Number(port), entry) : undefined);
  const losers = $derived(losersOf(server, protocol, Number(port), entry));
  const titleOf = (e: Entry) => fleet.protocol(e.protocol)?.title ?? e.protocol;
  const portNote = $derived(rival ? t("entry.gives", { port, name: titleOf(rival) }) : losers.length ? t("entry.takes", { name: titleOf(losers[0]) }) : "");
  const noSite = $derived("site" in fields && !fields.site.trim() ? t("entry.noSite") : "");

  function take(id: string) {
    protocol = id;
    port = String(offer?.ports[id]?.[0] ?? "");
    fields = Object.fromEntries(Object.entries(fleet.protocol(id)?.fields ?? {}).map(([name, f]) => [name, name === "site" ? (offer?.site ?? "") : f.default]));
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
    [offer, protocol] = [undefined, ""];
    void loading.run(() => call("GET /servers/{id}/offer", { id: server.id })).then((done) => {
      if (!done) return;
      offer = done.value;
      const used = server.entries.map((e) => e.protocol);
      const known = fleet.state?.protocols.map((p) => p.id) ?? [];
      take(["vless-xhttp", "amneziawg", ...known].find((id) => !used.includes(id)) ?? known[0]);
    });
  }

  async function save(e: SubmitEvent) {
    e.preventDefault();
    isTried = true;
    if (badPort || noSite) return;
    const own = $state.snapshot(fields);
    const edit = { port: Number(port), fields: own, fine: xray === entry?.fine ? undefined : xray, links: isLinking === entry?.links ? undefined : isLinking };
    const done = await task.run(() => (entry ? call("PATCH /servers/{id}/entries/{entry}", { id: server.id, entry: entry.id, body: edit }) : call("POST /servers/{id}/entries", { id: server.id, body: { protocol, port: Number(port), fields: own } })));
    if (!done) return;
    open = false;
    await fleet.look(server, true);
  }
</script>

{#snippet setting(name: string)}
  {const f = $derived(info?.fields[name])}
  <Field label={words.maybe(`fields.${name}.label`, name)} hint={words.maybe(`fields.${name}.hint`)} error={isTried && name === "site" ? noSite : ""}>
    {#snippet children(field)}
      {#if f?.type === "choice"}
        <select class="input select" {...field} bind:value={fields[name]}>{#each f.options as o (o)}<option value={o}>{o}</option>{/each}</select>
      {:else if f?.type === "flag"}
        <input class="check" type="checkbox" {...field} bind:checked={() => fields[name] === "true", (on) => (fields[name] = String(on))} />
      {:else}
        <input class="input" autocapitalize="off" autocomplete="off" spellcheck="false" {...field} bind:value={fields[name]} />
      {/if}
    {/snippet}
  </Field>
{/snippet}

<Dialog bind:open title={entry ? t("entry.edit", { name: info?.title ?? "" }) : t("entry.add")}>
  <Problems list={loading.problems} />
  {#if loading.busy}<p class="waiting" role="status"><Icon name="loader" />{t("entry.looking")}</p>{/if}
  {#if info}
    <form class="form" onsubmit={save} novalidate>
      {#if !entry}
        <Field label={t("entry.protocol")} hint={words.maybe(`protocols.${protocol}`)}>
          {#snippet children(field)}<select class="input select" {...field} bind:value={() => protocol, take}>{#each fleet.state?.protocols ?? [] as p (p.id)}<option value={p.id}>{p.title}</option>{/each}</select>{/snippet}
        </Field>
      {/if}
      <Field label={t("entry.portOf", { network: info.network.toUpperCase() })} hint={portNote} error={isTried ? badPort : ""}>
        {#snippet children(field)}<input class="input port" inputmode="numeric" maxlength="5" {...field} bind:value={port} />{/snippet}
      </Field>
      {#each main as name (name)}{@render setting(name)}{/each}
      {#if fine.length || entry}<details><summary class="link">{t("entry.fine")}</summary><div class="form">{#each fine as name (name)}{@render setting(name)}{/each}
        {#if entry && info.links && linkers.length > 1}<label class="check-line"><input class="check" type="checkbox" bind:checked={isLinking} /><span>{t("entry.links")}<span class="muted small">{t("entry.linksAbout")}</span></span></label>{/if}
        {#if entry && !info.tellsList}<FineField bind:value={xray} kind="entry" />{/if}</div></details>{/if}
      {#if entry}<Callout level="warning">{t("entry.newLinks")}</Callout>{/if}
      <Problems list={task.problems} />
      <Submit {task} text={entry ? t("save") : t("entry.add")} oncancel={() => (open = false)} />
    </form>
  {/if}
</Dialog>
