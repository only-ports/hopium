<!-- What one person has: links, files for phones, and what can be done with them. -->
<script lang="ts">
  import type { Access, Problem, ProfileEdit } from "../api.ts";
  import { call } from "../call.ts";
  import { accessOf, fleet } from "../fleet.svelte.ts";
  import { kept } from "../kept.svelte.ts";
  import Callout from "../parts/Callout.svelte";
  import Dialog from "../parts/Dialog.svelte";
  import Field from "../parts/Field.svelte";
  import Icon from "../parts/Icon.svelte";
  import Info from "../parts/Info.svelte";
  import LimitField from "../parts/LimitField.svelte";
  import Page from "../parts/Page.svelte";
  import Picks from "../parts/Picks.svelte";
  import Problems from "../parts/Problems.svelte";
  import Status from "../parts/Status.svelte";
  import Submit from "../parts/Submit.svelte";
  import UntilField from "../parts/UntilField.svelte";
  import Usage from "../parts/Usage.svelte";
  import { router } from "../router.svelte.ts";
  import { Task } from "../task.svelte.ts";
  import { limitNote, parseLimit, writeLimit } from "../units.ts";
  import { t, words } from "../words.svelte.ts";
  import Connect from "./Connect.svelte";
  import NoServers from "./NoServers.svelte";

  let { id }: { id: string } = $props();
  const profile = $derived(fleet.profile(id)!);
  const loading = new Task();
  const task = new Task();
  const links = $derived(kept.links[id] ?? []);
  /** It is written down, but some servers do not know it yet. */
  let waits = $state.raw<Problem[]>([]);
  let dialog = $state<"edit" | "replace" | "delete">();
  let form = $state({ name: "", until: "", group: "", limit: parseLimit(""), isOwn: false, routes: [] as string[] });
  let isTried = $state(false);
  const group = $derived(fleet.state?.groups.find((g) => g.id === profile.group));
  const routes = $derived(fleet.state?.routes.filter((r) => profile.routes.includes(r.id)) ?? []);

  async function load() {
    await loading.run(() => kept.readLinks(id));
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

{#snippet status()}<Status health={accessOf(profile)} />{/snippet}
{#snippet actions()}<button class="button secondary" type="button" onclick={() => open("edit")}><Icon name="edit" />{t("edit")}</button>{/snippet}

<Page
  title={profile.name}
  back={{ label: t("access.title"), href: "/access" }}
  {status}
  {actions}
  more={[
    { label: t(profile.off ? "turnOn" : "turnOff"), icon: "power", run: () => void edit({ off: !profile.off }) },
    { label: t("access.replace"), icon: "key", isDanger: true, run: () => open("replace") },
    { label: t("delete"), icon: "trash", isDanger: true, run: () => open("delete") },
  ]}
>
  <Problems list={waits} level="warning" />
  {#if !dialog}<Problems list={task.problems} />{/if}
  {#if profile.spent}<Callout level="warning">{t("access.spentAbout")}</Callout>{/if}
  {#if profile.off || profile.ended}<Callout level="warning">{t("access.notNow")}</Callout>{/if}
  <div class="block">
    <dl class="stats">
      <div><dt><Icon name="chart" size={14} />{t("traffic.title")}</dt><dd><Usage used={profile.used} limit={profile.limit} note={profile.limit ? limitNote(profile.traffic) : ""} />{#if group?.limit}<Usage used={group.used} limit={group.limit} note={t("limit.whole")} />{/if}</dd></div>
      <div><dt><Icon name="calendar" size={14} />{t("until.label")}</dt><dd>{profile.until ? words.day(profile.until) : t("until.none")}{#if profile.until && !profile.ownUntil}<span class="muted small">{t("until.group")}</span>{/if}</dd></div>
      {#if group}<div><dt><Icon name="people" size={14} />{t("access.group")}</dt><dd><a href="/access/groups/{group.id}">{group.name}</a></dd></div>{/if}
      <div><dt><Icon name="route" size={14} />{t("groups.routes")}</dt><dd>{#each routes as r (r.id)}<a href="/routes/{r.id}">{r.name}</a>{:else}—{/each}{#if profile.ownRoutes}<span class="muted small">{t("routes.own")}</span>{/if}</dd></div>
      <div><dt><Icon name="refresh" size={14} />{t("access.settings")}<Info text={t("access.takenAbout")} /></dt><dd>
        {#each profile.taken as x (`${x.phone} ${x.page}`)}
          <span class="taken">{#if x.page || x.phone}<span class="muted small">{x.page ? t("access.byPage") : t("access.client", { n: x.phone })}</span>{/if}<Status health={{ level: x.fresh ? "good" : "warning", text: x.fresh ? "access.fresh" : "access.stale" }} values={{ time: words.moment(x.at) }} /></span>
        {:else}<span class="muted">{t("access.neverAsked")}</span>{/each}
      </dd></div>
    </dl>
  </div>
  <Problems list={loading.problems} />
  {#if !fleet.servers.length}<NoServers />{/if}
  {#if links.length || profile.page}<Connect {profile} {links} />{/if}
</Page>

<Dialog bind:open={() => dialog === "edit", () => (dialog = undefined)} title={profile.name}>
  <form class="form" onsubmit={save} novalidate>
    <Field label={t("name")}>{#snippet children(field)}<input class="input" maxlength="60" {...field} bind:value={form.name} />{/snippet}</Field>
    {#if group && (fleet.state?.groups.length ?? 0) > 1}
      <Field label={t("access.group")}>{#snippet children(field)}<select class="input select" {...field} bind:value={form.group}>{#each fleet.state!.groups as g (g.id)}<option value={g.id}>{g.name}</option>{/each}</select>{/snippet}</Field>
    {/if}
    <LimitField bind:value={form.limit} error={isTried && writeLimit(form.limit) === undefined ? t("limit.wrong") : ""} />
    <UntilField bind:value={form.until} usual={group?.until} />
    {#if group}<label class="check-line"><input class="check" type="checkbox" bind:checked={form.isOwn} /><span>{t("access.ownRoutes")}</span></label>{/if}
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
