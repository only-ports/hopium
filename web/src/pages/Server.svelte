<script lang="ts">
  import type { Entry } from "../api.ts";
  import { call } from "../call.ts";
  import { fleet, healthOf, isBad, isBlocking, isWaiting, hasAlso, rivalOf, siteOf } from "../fleet.svelte.ts";
  import Callout from "../parts/Callout.svelte";
  import Dialog from "../parts/Dialog.svelte";
  import Field from "../parts/Field.svelte";
  import FineField from "../parts/FineField.svelte";
  import Icon from "../parts/Icon.svelte";
  import Page from "../parts/Page.svelte";
  import Problems from "../parts/Problems.svelte";
  import Section from "../parts/Section.svelte";
  import Status from "../parts/Status.svelte";
  import Submit from "../parts/Submit.svelte";
  import { router } from "../router.svelte.ts";
  import { Task } from "../task.svelte.ts";
  import { t, words } from "../words.svelte.ts";
  import Blocked from "./Blocked.svelte";
  import EntryDialog from "./EntryDialog.svelte";
  import Exits from "./Exits.svelte";
  import PhoneNotice from "./PhoneNotice.svelte";
  import PlanDialog from "./PlanDialog.svelte";

  let { id }: { id: string } = $props();
  // The page goes away together with the server.
  const server = $derived(fleet.server(id)!);
  const look = $derived(server.look);
  const job = $derived(server.job);
  const bad = $derived(server.look?.state === "works" ? server.entries.filter(isBad) : []);
  const isBusy = $derived(job?.state === "running" || job?.state === "queued");
  const isLooking = $derived(!!fleet.looking[id]);
  const known = $derived(look?.problems.find((p) => p.code === "host-key-changed" || p.code === "host-key-new")?.values?.key);
  /** Nobody gets in while the firewall is closed, so this comes before everything else. */
  const closed = $derived(look?.advice.find((a) => a.code === "advice-firewall"));
  const advice = $derived(look?.advice.filter((a) => a !== closed && !isBlocking(a)) ?? []);
  const steps = ["connect", "programs", "apply", "look"] as const;
  const at = $derived(steps.indexOf((job?.step || "connect") as (typeof steps)[number]));

  const improving = new Task();
  let improved = $state("");
  const editing = new Task();
  const removing = new Task();
  const starting = new Task();
  const checking = new Task();
  let isFineOpen = $state(false);
  let fine = $state("");
  let isPlanOpen = $state(false);
  let isEntryOpen = $state(false);
  let entry = $state.raw<Entry>();
  let entryToRemove = $state.raw<Entry>();
  let isEditOpen = $state(false);
  let isRemoveOpen = $state(false);
  let form = $state({ name: "", address: "", ssh: "" });
  let code = $state("");
  let isGone = $state(false);

  // svelte-ignore state_referenced_locally
  void fleet.look(server);
  $effect(() => {
    const here = id;
    // While the page is being taken down it still sees the server, so ask a moment later.
    return () => queueMicrotask(() => !fleet.server(here) && router.parts[1] === here && router.replace("/servers"));
  });

  const isImproving = (advice: string) => improving.busy && improved === advice;
  const titleOf = (e: Entry) => fleet.protocol(e.protocol)?.title ?? e.protocol;

  function openEntry(e?: Entry) {
    entry = e;
    isEntryOpen = true;
  }

  function openEdit() {
    form = { name: server.name, address: server.address, ssh: server.ssh };
    isEditOpen = true;
  }

  async function saveEdit(e: SubmitEvent) {
    e.preventDefault();
    const body = { name: form.name.trim(), address: form.address.trim(), ssh: form.ssh.trim() };
    if (!(await editing.run(() => call("PATCH /servers/{id}", { id, body })))) return;
    isEditOpen = false;
    await fleet.load();
    await fleet.look(server, true);
  }

  /** A look from inside, and then through every entry like a phone. */
  async function checkAll() {
    await fleet.look(server, true);
    if (server.look?.state === "works") await checking.run(() => call("POST /servers/{id}/check", { id }));
    await fleet.load();
  }

  async function saveFine(e: SubmitEvent) {
    e.preventDefault();
    if (!(await editing.run(() => call("PATCH /servers/{id}", { id, body: { fine } })))) return;
    isFineOpen = false;
    await fleet.load();
  }

  async function trust(key: string) {
    if (await editing.run(() => call("PATCH /servers/{id}", { id, body: { key } }))) await fleet.look(server, true);
  }

  async function improve(advice: string) {
    improved = advice;
    await improving.run(() => call("POST /servers/{id}/improve", { id, body: { advice } }));
    await fleet.load();
  }

  /** Nothing of ours is there, so there is nothing to compare with. */
  async function install() {
    await starting.run(() => call("POST /servers/{id}/apply", { id, body: { plan: "" } }));
    await fleet.load();
  }

  async function removeEntry(e: SubmitEvent) {
    e.preventDefault();
    const { id: one } = entryToRemove!;
    if (!(await removing.run(() => call("DELETE /servers/{id}/entries/{entry}", { id, entry: one })))) return;
    entryToRemove = undefined;
    await fleet.load();
    await fleet.look(server, true);
  }

  async function remove(e: SubmitEvent) {
    e.preventDefault();
    if (!(await removing.run(() => call("POST /servers/{id}/remove", { id, body: { code, gone: isGone } })))) return;
    isRemoveOpen = false;
    await fleet.load();
  }
</script>

{#snippet status()}<Status health={healthOf(server, isLooking)} />{/snippet}
{#snippet actions()}
  <button class="button secondary" type="button" disabled={isLooking || isBusy || checking.busy} aria-busy={isLooking || checking.busy} onclick={checkAll}><Icon name={isLooking || checking.busy ? "loader" : "refresh"} />{t("server.check")}</button>
{/snippet}

{#snippet also(e: Entry)}
  {const rival = $derived(server && rivalOf(server, e.protocol, e.port, e))}
  {#if hasAlso(e.protocol, e.fields)}<span class="row-note">{rival ? t("entry.without", { port: e.port, name: titleOf(rival) }) : t("entry.with")}</span>{/if}
{/snippet}
{#snippet addEntry()}<button class="button secondary" type="button" disabled={isBusy} onclick={() => openEntry()}><Icon name="plus" />{t("entry.add")}</button>{/snippet}
{#snippet openFine()}<button class="button secondary" type="button" onclick={() => { fine = server.fine; editing.problems = []; isFineOpen = true; }}><Icon name="edit" />{t("edit")}</button>{/snippet}
{#snippet edit()}<button class="button secondary" type="button" disabled={isBusy} onclick={openEdit}><Icon name="edit" />{t("edit")}</button>{/snippet}
<Page title={server.name} back={{ label: t("servers.title"), href: "/servers" }} {status} {actions}>
  {#if job && isBusy}
    <section class="block" aria-label={t(job.kind === "remove" ? "health.removing" : "health.installing")}>
      <div class="block-body">
        {#if job.kind === "remove"}
          <p class="waiting" role="status"><Icon name="loader" />{t("server.removing")}</p>
        {:else}
          <ol class="progress">
            {#each steps as one, i (one)}
              <li class={i < at ? "done" : i === at ? "now" : "later"}>{#if i <= at}<Icon name={i < at ? "check" : "loader"} />{:else}<span class="dot"></span>{/if}{t(`job.${one}`)}</li>
            {/each}
          </ol>
          <p class="muted small" role="status">{t("job.about")}</p>
        {/if}
      </div>
    </section>
  {:else}
    {#if job?.state === "failed"}
      <Callout level="danger"><p><b>{t(job.kind === "remove" ? "job.notRemoved" : "job.failed")}</b></p>{#each job.problems as p, i (i)}<p>{words.problem(p)}</p>{/each}</Callout>
    {/if}
    {#if look?.problems.length}<Problems list={look.problems} level={look.state === "unreachable" ? "danger" : "warning"} />{/if}
    <Problems list={look?.advice.filter(isBlocking) ?? []} level="warning" />
    {#if known}
      <div class="actions"><button class="button secondary" type="button" disabled={editing.busy} onclick={() => trust(known)}>{t("server.trust")}</button></div>
    {/if}

    {#if look?.state === "empty" || (look?.plan?.first && isWaiting(look))}
      <section class="notice">
        <div><h2 class="block-title">{t("server.empty")}</h2><p class="muted small">{t("server.emptyAbout")}</p></div>
        <button class="button primary" type="button" disabled={starting.busy} onclick={install}>{job?.state === "failed" ? t("retry") : t("new.install")}</button>
      </section>
      <Problems list={starting.problems} />
    {:else if isWaiting(look) && !fleet.state?.waiting.some((w) => w.server === id)}
      <section class="notice">
        <div><h2 class="block-title">{t("server.changes", { count: look!.plan!.changes.length })}</h2><p class="muted small">{t("server.changesAbout")}</p></div>
        <button class="button primary" type="button" onclick={() => (isPlanOpen = true)}>{t("server.see")}</button>
      </section>
    {:else if closed}
      <section class="notice">
        <div><h2 class="block-title">{t("server.closed")}</h2><p class="muted small">{words.problem(closed)}</p></div>
        <button class="button primary" type="button" disabled={improving.busy} aria-busy={isImproving(closed.code)} onclick={() => improve(closed.code)}>{#if isImproving(closed.code)}<Icon name="loader" />{/if}{t("server.openPorts")}</button>
      </section>
    {:else if look?.state === "works" && !fleet.profiles.some((p) => p.connected)}
      <PhoneNotice />
    {/if}
    <Problems list={improving.problems} />
  {/if}

  {#if bad.length && !isBusy}<Blocked {server} {bad} onport={openEntry} onprotocol={() => openEntry()} />{/if}

  <Section title={t("server.entries")} isFlush actions={addEntry}>
    <ul class="rows">
      {#each server.entries as e (e.id)}
        <li class="row">
          <span class="row-main"><span class="row-title">{titleOf(e)}</span><span class="row-note">{t("entry.port", { port: e.port })}/{fleet.protocol(e.protocol)?.network}{siteOf(e) ? `, ${siteOf(e)}` : ""}</span>{@render also(e)}{#if e.check}<span class={["row-note", { warning: isBad(e) }]}>{#if isBad(e)}<Icon name="warning" size={14} />{/if}{t(`entry.${e.check.state}`, { ms: e.check.milliseconds })}{e.check.noHttp3 ? `, ${t("entry.noHttp3")}` : ""}</span>{/if}</span>
          <span class="actions">
            <button class="button quiet icon-only" type="button" disabled={isBusy} aria-label="{t('edit')}: {titleOf(e)}" title={t("edit")} onclick={() => openEntry(e)}><Icon name="edit" /></button>
            {#if server.entries.length > 1}<button class="button quiet icon-only" type="button" disabled={isBusy} aria-label="{t('delete')}: {titleOf(e)}" title={t("delete")} onclick={() => (entryToRemove = e)}><Icon name="trash" /></button>{/if}
          </span>
        </li>
      {/each}
    </ul>
  </Section>

  <Exits {server} />

  {#if advice.length && !isBusy}
    <Section title={t("server.advice")} isFlush>
      <ul class="rows">
        {#each advice as one, i (i)}
          <li class="row">
            <p class="row-main">{words.problem(one)}</p>
            {#if one.code === "advice-bbr"}<button class="button secondary" type="button" disabled={improving.busy} aria-busy={isImproving(one.code)} onclick={() => improve(one.code)}>{#if isImproving(one.code)}<Icon name="loader" />{/if}{t("server.bbr")}</button>{/if}
          </li>
        {/each}
      </ul>
    </Section>
  {/if}

  <Section title={t("server.about")} actions={edit}>
    <dl class="facts">
      <div><dt>{t("server.address")}</dt><dd>{server.address}</dd></div>
      <div><dt>SSH</dt><dd>{server.ssh}</dd></div>
      {#if look?.os}<div><dt>{t("server.system")}</dt><dd>{look.os}</dd></div>{/if}
      {#if look?.xray}<div><dt>Xray</dt><dd>{look.xray}</dd></div>{/if}
      {#if look?.os}<div><dt>BBR</dt><dd>{t(look.bbr ? "on" : "off")}</dd></div>{/if}
      {#if look}<div><dt>{t("server.checked")}</dt><dd>{words.moment(look.at)}</dd></div>{/if}
    </dl>
  </Section>
  <Problems list={checking.problems} level="warning" />
  <Section title={t("fine.title")} actions={openFine}>{#if server.fine}<pre class="mono small fine-text">{server.fine.trimEnd()}</pre>{:else}<p class="muted">{t("fine.none")}</p>{/if}</Section>
  <div class="actions"><button class="button danger" type="button" disabled={isBusy} onclick={() => { code = ""; isGone = false; removing.problems = []; isRemoveOpen = true; }}>{t("server.remove")}</button></div>
</Page>

<Dialog bind:open={isFineOpen} title={t("fine.title")} isWide>
  <form class="form" onsubmit={saveFine} novalidate>
    <FineField bind:value={fine} kind="server" />
    <Problems list={editing.problems} />
    <Submit task={editing} text={t("save")} oncancel={() => (isFineOpen = false)} />
  </form>
</Dialog>

<PlanDialog {server} bind:open={isPlanOpen} />
<EntryDialog {server} {entry} bind:open={isEntryOpen} />

<Dialog bind:open={isEditOpen} title={t("server.about")}>
  <form class="form" onsubmit={saveEdit} novalidate>
    <Field label={t("server.name")}>{#snippet children(field)}<input class="input" maxlength="60" {...field} bind:value={form.name} />{/snippet}</Field>
    <Field label={t("server.address")} hint={t("server.addressHint")}>{#snippet children(field)}<input class="input" autocapitalize="off" spellcheck="false" {...field} bind:value={form.address} />{/snippet}</Field>
    <Field label="SSH" hint={t("server.sshHint")}>{#snippet children(field)}<input class="input" autocapitalize="off" spellcheck="false" {...field} bind:value={form.ssh} />{/snippet}</Field>
    <Problems list={editing.problems} />
    <Submit task={editing} text={t("save")} oncancel={() => (isEditOpen = false)} />
  </form>
</Dialog>

<Dialog bind:open={() => !!entryToRemove, () => (entryToRemove = undefined)} title={t("entry.remove", { name: entryToRemove ? titleOf(entryToRemove) : "" })}>
  <form class="form" onsubmit={removeEntry}>
    <p>{t("entry.removeAbout")}</p>
    <Problems list={removing.problems} />
    <Submit task={removing} text={t("delete")} isDanger oncancel={() => (entryToRemove = undefined)} />
  </form>
</Dialog>

<Dialog bind:open={isRemoveOpen} title={t("server.removeTitle", { name: server.name })}>
  <form class="form" onsubmit={remove} novalidate>
    <p>{t("server.removeAbout")}</p>
    <label class="check-line"><input class="check" type="checkbox" bind:checked={isGone} /><span>{t("server.gone")}<span class="muted small">{t("server.goneAbout")}</span></span></label>
    <Field label={t("code.label")}>{#snippet children(field)}<input class="input mono code" autocomplete="one-time-code" {...field} bind:value={code} />{/snippet}</Field>
    <Problems list={removing.problems} />
    <Submit task={removing} text={t("server.remove")} isDanger oncancel={() => (isRemoveOpen = false)} />
  </form>
</Dialog>
