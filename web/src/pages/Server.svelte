<script lang="ts">
  import type { Entry, Problem } from "../api.ts";
  import { call } from "../call.ts";
  import JobLog from "../changes/JobLog.svelte";
  import { fleet, hasAlso, healthOf, isBad, isBlocking, isWaiting, networksOf, rivalOf, siteOf } from "../fleet.svelte.ts";
  import { unfold } from "../motion.ts";
  import Actions from "../parts/Actions.svelte";
  import Callout from "../parts/Callout.svelte";
  import Dialog from "../parts/Dialog.svelte";
  import Field from "../parts/Field.svelte";
  import FineField from "../parts/FineField.svelte";
  import Icon from "../parts/Icon.svelte";
  import Info from "../parts/Info.svelte";
  import Mark from "../parts/Mark.svelte";
  import type { MenuItem } from "../parts/Menu.svelte";
  import Page from "../parts/Page.svelte";
  import Port from "../parts/Port.svelte";
  import Problems from "../parts/Problems.svelte";
  import ProofField from "../parts/ProofField.svelte";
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
  /** Nobody can knock at a port of UDP, but the panel has come in there with a key of its own. */
  const isOpen = (a: Problem) => a.code === "advice-udp" && server.entries.some((e) => String(e.port) === a.values?.port && e.check?.state === "works" && fleet.protocol(e.protocol)?.network === "udp");
  const advice = $derived(look?.advice.filter((a) => a !== closed && !isBlocking(a) && !isOpen(a)) ?? []);
  let isLogOpen = $state(false);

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

  /** Nothing answers there before it is applied, so an old check says nothing either. */
  const isNew = (e: Entry) => !!fleet.state?.waiting.find((w) => w.server === id)?.changes.some((c) => c.kind === "entry" && c.action !== "-" && c.name === e.protocol && c.port === e.port);
  const isRival = (e: Entry) => hasAlso(e.protocol, e.fields) && !!rivalOf(server, e.protocol, e.port, e);
  const entryItems = (e: Entry): MenuItem[] => [
    { label: t("edit"), icon: "edit", run: () => openEntry(e) },
    ...(server.entries.length > 1 ? [{ label: t("delete"), icon: "trash" as const, isDanger: true, run: () => (entryToRemove = e) }] : []),
  ];
  const more = $derived<MenuItem[]>([
    { label: t("edit"), icon: "edit", isOff: isBusy, run: openEdit },
    { label: t("fine.label"), icon: "sliders", isOff: isBusy, run: () => ([fine, editing.problems, isFineOpen] = [server.fine, [], true]) },
    { label: t("server.remove"), icon: "trash", isDanger: true, isOff: isBusy, run: () => ([code, isGone, removing.problems, isRemoveOpen] = ["", false, [], true]) },
  ]);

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
{#snippet logToggle()}<button class="button secondary" type="button" aria-expanded={isLogOpen} onclick={() => (isLogOpen = !isLogOpen)}>{t(isLogOpen ? "job.hide" : "job.show")}</button>{/snippet}
{#snippet addEntry()}<button class="button secondary" type="button" disabled={isBusy} onclick={() => openEntry()}><Icon name="plus" />{t("add")}</button>{/snippet}

<Page title={server.name} back={{ label: t("servers.title"), href: "/servers" }} {status} {actions} {more} onrename={isBusy ? undefined : openEdit}>
  {#if job && isBusy}
    <div transition:unfold>
      <Section title={t(job.kind === "remove" ? "health.removing" : "job.title")} icon="sliders" note={job.kind === "remove" ? undefined : t("job.about")}>
        {#if !job.steps.length}
          <p class="waiting" role="status"><Icon name="loader" />{t(job.kind === "remove" ? "server.removing" : job.state === "queued" ? "changes.queued" : "changes.running")}</p>
        {:else}<JobLog {job} />{/if}
      </Section>
    </div>
  {:else}
    {#if job?.state === "failed"}
      <Callout level="danger"><p><b>{t(job.kind === "remove" ? "job.notRemoved" : "job.failed")}</b></p>{#each job.problems as p, i (i)}<p>{words.problem(p)}</p>{/each}</Callout>
      {#if job.steps.length}<Section title={t("job.log")} icon="history"><JobLog {job} /></Section>{/if}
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
        <h2 class="block-title">{t("server.changes", { count: look!.plan!.changes.length })}</h2>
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

  <div class="block">
    <dl class="stats">
      <div><dt><Icon name="globe" size={14} />{t("server.address")}</dt><dd class="mono">{server.address}</dd></div>
      <div><dt><Icon name="nodes" size={14} />{t("server.system")}</dt><dd>{look?.os || "—"}</dd></div>
      <div><dt><Icon name="layers" size={14} />Xray</dt><dd>{look?.xray || "—"}</dd></div>
      <div><dt><Icon name="zap" size={14} />BBR<Info text={t("server.bbrAbout")} /></dt><dd>{#if look?.os}{#if look.bbr}{t("on")}{:else}<button class="link-button" type="button" disabled={improving.busy || isBusy} aria-busy={isImproving("advice-bbr")} onclick={() => improve("advice-bbr")}>{t("turnOn")}</button>{/if}{:else}—{/if}</dd></div>
      <div><dt><Icon name="history" size={14} />{t("server.checked")}</dt><dd>{look ? words.moment(look.at) : "—"}</dd></div>
    </dl>
  </div>

  <Section title={t("server.entries")} icon="door" count={server.entries.length} info={t("entry.about")} isFlush actions={addEntry}>
    <ul class="rows">
      {#each server.entries as e (e.id)}
        <li class="row">
          <Mark protocol={e.protocol} />
          <span class="row-main">
            <span class="row-title">{titleOf(e)}</span>
            <span class="chips">
              <Port port={e.port} networks={networksOf(server, e)} />
              {#if siteOf(e)}<span class="chip mono"><Icon name="globe" size={12} />{siteOf(e)}</span>{/if}
              {#if isRival(e)}<span class="chip">{t("entry.without")}<Info text={t("entry.withoutAbout", { port: e.port, name: titleOf(rivalOf(server, e.protocol, e.port, e)!) })} /></span>{/if}
              {#if e.check?.noHttp3}<span class="chip warning">{t("entry.noHttp3")}</span>{/if}
              {#if e.fine}<span class="chip">{t("fine.title")}</span>{/if}
            </span>
          </span>
          {#if isNew(e)}<span class="chip">{t("entry.waits")}</span>{:else if e.check}<Status health={{ level: isBad(e) ? "warning" : e.check.state === "works" ? "good" : "off", text: `entry.${e.check.state}` }} values={{ ms: e.check.milliseconds }} title={t("entry.checkAbout")} />{/if}
          <Actions name={titleOf(e)} items={entryItems(e)} isOff={isBusy} />
        </li>
      {/each}
    </ul>
  </Section>

  <Exits {server} />

  {#if advice.length && !isBusy}
    <Section title={t("server.advice")} icon="info" isFlush>
      <ul class="rows">
        {#each advice as one, i (i)}<li class="row"><Mark icon="info" /><p class="row-main"><span>{words.problem(one)}</span>{#each words.checks(one) as c (c)}<span class="row-note">{c}</span>{/each}</p>{#if one.code === "advice-bbr"}<button class="button secondary" type="button" disabled={improving.busy} aria-busy={isImproving(one.code)} onclick={() => improve(one.code)}>{#if isImproving(one.code)}<Icon name="loader" />{/if}{t("server.bbr")}</button>{/if}</li>{/each}
      </ul>
    </Section>
  {/if}
  <Problems list={checking.problems} level="warning" />
  {#if job?.state === "done" && job.steps.length}
    <Section title={t("job.log")} icon="history" actions={logToggle}>
      <p class="muted">{words.moment(job.ended)}, {t("job.took", { n: words.number(Math.max(1, job.ended - job.started)) })}</p>
      {#if isLogOpen}<div transition:unfold><JobLog {job} /></div>{/if}
    </Section>
  {/if}
  {#if server.fine}<Section title={t("fine.label")} icon="sliders"><pre class="mono small fine-text">{server.fine.trimEnd()}</pre></Section>{/if}
</Page>

<Dialog bind:open={isFineOpen} title={t("fine.label")} isWide>
  <form class="form" onsubmit={saveFine} novalidate>
    <FineField bind:value={fine} kind="server" />
    <Problems list={editing.problems} />
    <Submit task={editing} text={t("save")} oncancel={() => (isFineOpen = false)} />
  </form>
</Dialog>

<PlanDialog {server} bind:open={isPlanOpen} />
<EntryDialog {server} {entry} bind:open={isEntryOpen} />

<Dialog bind:open={isEditOpen} title={server.name}>
  <form class="form" onsubmit={saveEdit} novalidate>
    <Field label={t("server.name")}>{#snippet children(field)}<input class="input" maxlength="60" {...field} bind:value={form.name} />{/snippet}</Field>
    <Field label={t("server.address")} info={t("server.addressHint")}>{#snippet children(field)}<input class="input mono" autocapitalize="off" spellcheck="false" {...field} bind:value={form.address} />{/snippet}</Field>
    <Field label="SSH">{#snippet children(field)}<input class="input mono" autocapitalize="off" spellcheck="false" placeholder="root@203.0.113.10:22" {...field} bind:value={form.ssh} />{/snippet}</Field>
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
    <ProofField bind:value={code} />
    <Problems list={removing.problems} />
    <Submit task={removing} text={t("server.remove")} isDanger oncancel={() => (isRemoveOpen = false)} />
  </form>
</Dialog>
