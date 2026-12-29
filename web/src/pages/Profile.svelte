<!-- What one person has: links, files for phones, and what can be done with them. -->
<script lang="ts">
  import type { Access, Link, Problem, ProfileEdit } from "../api.ts";
  import { call } from "../call.ts";
  import { accessOf, fleet } from "../fleet.svelte.ts";
  import CopyLine from "../parts/CopyLine.svelte";
  import Dialog from "../parts/Dialog.svelte";
  import Field from "../parts/Field.svelte";
  import Icon from "../parts/Icon.svelte";
  import LimitField from "../parts/LimitField.svelte";
  import Page from "../parts/Page.svelte";
  import Picks from "../parts/Picks.svelte";
  import Problems from "../parts/Problems.svelte";
  import Qr from "../parts/Qr.svelte";
  import Section from "../parts/Section.svelte";
  import Status from "../parts/Status.svelte";
  import Submit from "../parts/Submit.svelte";
  import Usage from "../parts/Usage.svelte";
  import { router } from "../router.svelte.ts";
  import { Task } from "../task.svelte.ts";
  import { limitNote, parseLimit, writeLimit } from "../units.ts";
  import { t, words } from "../words.svelte.ts";
  import NoServers from "./NoServers.svelte";
  import PageLink from "./PageLink.svelte";
  import PhoneFile from "./PhoneFile.svelte";

  let { id }: { id: string } = $props();
  const profile = $derived(fleet.profile(id)!);
  const loading = new Task();
  const task = new Task();
  let links = $state.raw<Link[]>([]);
  /** It is written down, but some servers do not know it yet. */
  let waits = $state.raw<Problem[]>([]);
  let dialog = $state<"edit" | "replace" | "delete">();
  let form = $state({ name: "", until: "", group: "", limit: parseLimit(""), isOwn: false, routes: [] as string[] });
  let isTried = $state(false);
  const group = $derived(fleet.state?.groups.find((g) => g.id === profile.group));
  const routes = $derived(fleet.state?.routes.filter((r) => profile.routes.includes(r.id)) ?? []);

  async function load() {
    const done = await loading.run(() => call("GET /profiles/{id}/links", { id }));
    if (done) links = done.value;
  }
  void load();

  async function change(work: () => Promise<Access>) {
    const done = await task.run(work);
    if (!done) return false;
    waits = done.value.problems;
    dialog = undefined;
    return true;
  }

  async function edit(body: ProfileEdit) {
    if (!(await change(() => call("PATCH /profiles/{id}", { id, body })))) return;
    await fleet.load();
    await load();
  }

  function open(which: typeof dialog) {
    task.problems = [];
    form = { name: profile.name, until: profile.ownUntil ? profile.until : "", group: profile.group, limit: parseLimit(profile.traffic), isOwn: profile.ownRoutes, routes: profile.routes };
    isTried = false;
    dialog = which;
  }

  function save(e: SubmitEvent) {
    e.preventDefault();
    isTried = true;
    const name = form.name.trim();
    const traffic = writeLimit(form.limit);
    if (!name || traffic === undefined || (form.isOwn && !form.routes.length)) return;
    const until = profile.ownUntil ? profile.until : "";
    void edit({
      name: name === profile.name ? undefined : name,
      until: form.until === until ? undefined : form.until,
      group: form.group === profile.group ? undefined : form.group,
      traffic: traffic === profile.traffic ? undefined : traffic,
      routes: form.isOwn ? form.routes : profile.ownRoutes ? [] : undefined,
    });
  }

  async function replace(e: SubmitEvent) {
    e.preventDefault();
    if (!(await change(() => call("POST /profiles/{id}/replace", { id })))) return;
    await fleet.load();
    await load();
  }

  async function remove(e: SubmitEvent) {
    e.preventDefault();
    if (!(await change(() => call("DELETE /profiles/{id}", { id })))) return;
    router.replace("/access");
    await fleet.load();
  }
</script>

{#snippet separate()}
  {#each links as link (link.title)}
    <Section title={link.title}>
      {#if link.qr}
        <div class="link-block">
          <Qr code={link.qr} label={t("access.qr")} />
          <div class="stack">
            <p>{t("access.scan", { apps: (fleet.protocol(link.protocol)?.apps ?? []).join(", ") })}</p>
            <CopyLine value={link.text} label={link.title} />
            <p class="muted small">{t("access.anybody")}</p>
          </div>
        </div>
      {:else}
        <PhoneFile {profile} {link} />
      {/if}
    </Section>
  {/each}
{/snippet}
{#snippet status()}<Status health={accessOf(profile)} />{/snippet}
{#snippet actions()}
  <button class="button secondary" type="button" disabled={task.busy} aria-busy={task.busy && !dialog} onclick={() => edit({ off: !profile.off })}>{#if task.busy && !dialog}<Icon name="loader" />{/if}{t(profile.off ? "access.turnOn" : "access.turnOff")}</button>
  <button class="button secondary" type="button" onclick={() => open("edit")}><Icon name="edit" />{t("edit")}</button>
{/snippet}

<Page title={profile.name} back={{ label: t("access.title"), href: "/access" }} {status} {actions}>
  <Problems list={waits} level="warning" />
  {#if !dialog}<Problems list={task.problems} />{/if}
  <Section title={t("access.about")}>
    <dl class="facts">
      {#if group}<div><dt>{t("access.group")}</dt><dd><a class="link" href="/access/groups/{group.id}">{group.name}</a></dd></div>{/if}
      <div><dt>{t("groups.routes")}</dt><dd>{#each routes as r, i (r.id)}{i ? ", " : ""}<a class="link" href="/routes/{r.id}">{r.name}</a>{:else}—{/each}{#if profile.ownRoutes}<span class="muted small"> {t("routes.own")}</span>{/if}</dd></div>
      <div><dt>{t("traffic.title")}</dt><dd><Usage used={profile.used} limit={profile.limit} note={limitNote(profile.traffic)} />{#if group?.limit}<Usage used={group.used} limit={group.limit} note={t("limit.whole")} />{/if}</dd></div>
      <div><dt>{t("access.lastDay")}</dt><dd>{profile.until ? words.day(profile.until) : "—"}{#if profile.until && !profile.ownUntil}<span class="muted small"> {t("access.groupDay")}</span>{/if}</dd></div>
    </dl>
  </Section>
  {#if profile.spent}<p class="muted">{t("access.spentAbout")}</p>{/if}
  {#if profile.off || profile.ended}<p class="muted">{t("access.notNow")}</p>{/if}
  <Problems list={loading.problems} />
  {#if !fleet.servers.length}<NoServers />{/if}
  {#if profile.page}<PageLink {profile} />{/if}
  {#if profile.page && links.length}<details><summary class="link">{t("page.others")}</summary><div class="stack wide-gap">{@render separate()}</div></details>{:else}{@render separate()}{/if}
  <div class="actions">
    <button class="button danger" type="button" onclick={() => open("replace")}>{t("access.replace")}</button>
    <button class="button danger" type="button" onclick={() => open("delete")}>{t("delete")}</button>
  </div>
</Page>

<Dialog bind:open={() => dialog === "edit", () => (dialog = undefined)} title={profile.name}>
  <form class="form" onsubmit={save} novalidate>
    <Field label={t("access.name")}>{#snippet children(field)}<input class="input" maxlength="60" {...field} bind:value={form.name} />{/snippet}</Field>
    {#if group && (fleet.state?.groups.length ?? 0) > 1}
      <Field label={t("access.group")}>{#snippet children(field)}<select class="input select" {...field} bind:value={form.group}>{#each fleet.state!.groups as g (g.id)}<option value={g.id}>{g.name}</option>{/each}</select>{/snippet}</Field>
    {/if}
    <LimitField bind:value={form.limit} error={isTried && writeLimit(form.limit) === undefined ? t("limit.wrong") : ""} />
    <Field label={t("access.lastDay")} hint={group?.until && !form.until ? t("access.groupDay") : t("access.lastDayHint")}>{#snippet children(field)}<input class="input date" type="date" {...field} bind:value={form.until} />{/snippet}</Field>
    {#if group}<label class="check-line"><input class="check" type="checkbox" bind:checked={form.isOwn} /><span>{t("access.ownRoutes")}<span class="muted small">{t("access.ownRoutesHint")}</span></span></label>{/if}
    {#if form.isOwn}<Picks label={t("groups.routes")} options={fleet.state!.routes} bind:chosen={form.routes} />{/if}
    <Problems list={task.problems} />
    <Submit {task} text={t("save")} oncancel={() => (dialog = undefined)} />
  </form>
</Dialog>
<Dialog bind:open={() => dialog === "replace", () => (dialog = undefined)} title={t("access.replaceTitle")}>
  <form class="form" onsubmit={replace}>
    <p>{t("access.replaceAbout")}</p>
    <Problems list={task.problems} />
    <Submit {task} text={t("access.replace")} isDanger oncancel={() => (dialog = undefined)} />
  </form>
</Dialog>
<Dialog bind:open={() => dialog === "delete", () => (dialog = undefined)} title={t("access.deleteTitle", { name: profile.name })}>
  <form class="form" onsubmit={remove}>
    <p>{t("access.deleteAbout")}</p>
    <Problems list={task.problems} />
    <Submit {task} text={t("delete")} isDanger oncancel={() => (dialog = undefined)} />
  </form>
</Dialog>
