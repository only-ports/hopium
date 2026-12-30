<!-- People with the same routes and limits. What is changed here works at once. -->
<script lang="ts">
  import type { Access, GroupEdit, Problem } from "../api.ts";
  import { call } from "../call.ts";
  import { fleet } from "../fleet.svelte.ts";
  import Callout from "../parts/Callout.svelte";
  import Dialog from "../parts/Dialog.svelte";
  import Field from "../parts/Field.svelte";
  import Icon from "../parts/Icon.svelte";
  import LimitField from "../parts/LimitField.svelte";
  import Page from "../parts/Page.svelte";
  import Picks from "../parts/Picks.svelte";
  import Problems from "../parts/Problems.svelte";
  import Section from "../parts/Section.svelte";
  import Status from "../parts/Status.svelte";
  import Submit from "../parts/Submit.svelte";
  import UntilField from "../parts/UntilField.svelte";
  import Usage from "../parts/Usage.svelte";
  import { router } from "../router.svelte.ts";
  import { Task } from "../task.svelte.ts";
  import { limitNote, parseLimit, writeLimit } from "../units.ts";
  import { t, words } from "../words.svelte.ts";
  import ProfileRows from "./ProfileRows.svelte";

  let { id }: { id: string } = $props();
  const group = $derived(fleet.state!.groups.find((g) => g.id === id)!);
  const people = $derived(fleet.profiles.filter((p) => p.group === id));
  const routes = $derived(fleet.state!.routes.filter((r) => group.routes.includes(r.id)));
  const others = $derived(fleet.state!.groups.filter((g) => g.id !== id));
  const task = new Task();
  let waits = $state.raw<Problem[]>([]);
  let dialog = $state<"edit" | "delete">();
  let form = $state({ name: "", routes: [] as string[], until: "", limit: parseLimit("") });
  let to = $state("");
  let isTried = $state(false);

  async function change(work: () => Promise<Access>) {
    const done = await task.run(work);
    if (!done) return false;
    waits = done.value.problems;
    dialog = undefined;
    return true;
  }

  async function edit(body: GroupEdit) {
    if (await change(() => call("PATCH /groups/{id}", { id, body }))) await fleet.load();
  }

  function open(which: typeof dialog) {
    form = { name: group.name, routes: group.routes, until: group.until, limit: parseLimit(group.traffic) };
    [to, isTried, task.problems, dialog] = [others[0]?.id ?? "", false, [], which];
  }

  function save(e: SubmitEvent) {
    e.preventDefault();
    isTried = true;
    const traffic = writeLimit(form.limit);
    if (!form.name.trim() || traffic === undefined) return;
    void edit({ name: form.name, routes: form.routes, until: form.until, traffic });
  }

  async function remove(e: SubmitEvent) {
    e.preventDefault();
    if (!(await change(() => call("POST /groups/{id}/remove", { id, body: { to } })))) return;
    router.replace("/access");
    await fleet.load();
  }
</script>

{#snippet status()}{#if group.off}<Status health={{ level: "off", text: "isOff" }} />{/if}{/snippet}
{#snippet actions()}<button class="button secondary" type="button" onclick={() => open("edit")}><Icon name="edit" />{t("edit")}</button>{/snippet}

<Page
  title={group.name}
  back={{ label: t("access.title"), href: "/access" }}
  {status}
  {actions}
  more={[
    { label: t(group.off ? "turnOn" : "turnOff"), icon: "power", run: () => void edit({ off: !group.off }) },
    { label: t("delete"), icon: "trash", isDanger: true, run: () => open("delete") },
  ]}
>
  <Problems list={waits} level="warning" />
  {#if !dialog}<Problems list={task.problems} />{/if}
  {#if group.off}<Callout level="warning">{t("groups.off")}</Callout>{/if}
  <div class="block">
    <dl class="stats">
      <div><dt><Icon name="chart" size={14} />{t("traffic.title")}</dt><dd><Usage used={group.used} limit={group.limit} note={group.limit ? limitNote(group.traffic) : ""} /></dd></div>
      <div><dt><Icon name="calendar" size={14} />{t("until.label")}</dt><dd>{group.until ? words.day(group.until) : t("until.none")}</dd></div>
      <div><dt><Icon name="route" size={14} />{t("groups.routes")}</dt><dd>{#each routes as r (r.id)}<a href="/routes/{r.id}">{r.name}</a>{:else}<span class="muted">{t("groups.noRoutes")}</span>{/each}</dd></div>
    </dl>
  </div>
  <Section title={t("groups.members")} icon="people" count={people.length} isFlush>{#if people.length}<ProfileRows {people} />{:else}<p class="row muted">{t("groups.empty")}</p>{/if}</Section>
</Page>

<Dialog bind:open={() => dialog === "edit", () => (dialog = undefined)} title={group.name}>
  <form class="form" onsubmit={save} novalidate>
    <Field label={t("name")} error={isTried && !form.name.trim() ? t("noName") : ""}>{#snippet children(field)}<input class="input" maxlength="60" {...field} bind:value={form.name} />{/snippet}</Field>
    <Picks label={t("groups.routes")} options={fleet.state!.routes} bind:chosen={form.routes} />
    <LimitField label={t("groups.traffic")} bind:value={form.limit} error={isTried && writeLimit(form.limit) === undefined ? t("limit.wrong") : ""} />
    <UntilField bind:value={form.until} />
    <Problems list={task.problems} />
    <Submit {task} text={t("save")} oncancel={() => (dialog = undefined)} />
  </form>
</Dialog>

<Dialog bind:open={() => dialog === "delete", () => (dialog = undefined)} title={t("groups.delete", { name: group.name })}>
  <form class="form" onsubmit={remove}>
    {#if people.length}
      <Field label={t("groups.moveTo")}>{#snippet children(field)}<select class="input select" {...field} bind:value={to}>{#each others as g (g.id)}<option value={g.id}>{g.name}</option>{/each}<option value="">{t("groups.deleteAll")}</option></select>{/snippet}</Field>
      {#if !to}<Callout level="danger">{t("groups.deleteAllAbout")}</Callout>{/if}
    {/if}
    <Problems list={task.problems} />
    <Submit {task} text={t("delete")} isDanger oncancel={() => (dialog = undefined)} />
  </form>
</Dialog>
