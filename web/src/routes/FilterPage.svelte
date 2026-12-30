<!-- One list of sites. -->
<script lang="ts">
  import { call } from "../call.ts";
  import { fleet } from "../fleet.svelte.ts";
  import Confirm from "../parts/Confirm.svelte";
  import Field from "../parts/Field.svelte";
  import Icon from "../parts/Icon.svelte";
  import Mark from "../parts/Mark.svelte";
  import Page from "../parts/Page.svelte";
  import Problems from "../parts/Problems.svelte";
  import Section from "../parts/Section.svelte";
  import Submit from "../parts/Submit.svelte";
  import { router } from "../router.svelte.ts";
  import { Task } from "../task.svelte.ts";
  import { toasts } from "../toasts.svelte.ts";
  import { t } from "../words.svelte.ts";
  import FilterFields from "./FilterFields.svelte";
  import { routesWith } from "./target.ts";

  let { id }: { id: string } = $props();
  const list = $derived(fleet.state!.filters.find((f) => f.id === id)!);
  const sets = $derived(fleet.state!.ruleSets.filter((s) => s.rules.some((r) => r.filter === id)));
  const routes = $derived(routesWith((r) => r.filter === id));
  const task = new Task();
  const removing = new Task();
  let isRemoving = $state(false);
  let isTried = $state(false);
  // svelte-ignore state_referenced_locally
  let form = $state({ name: list.name, lines: list.lines.join("\n"), url: list.url });

  async function save(e: SubmitEvent) {
    e.preventDefault();
    isTried = true;
    const lines = form.lines.split("\n").map((l) => l.trim()).filter(Boolean);
    const url = form.url.trim();
    if (!form.name.trim() || (!lines.length && !url && !list.file)) return;
    if (!(await task.run(() => call("PATCH /filters/{id}", { id, body: { name: form.name, lines, url: url === list.url ? undefined : url } })))) return;
    await fleet.load();
    form.lines = list.lines.join("\n");
    toasts.show(t("saved"));
  }

  async function remove() {
    await call("DELETE /filters/{id}", { id });
    router.replace("/routes");
    await fleet.load();
  }
</script>

<Page title={list.name} back={{ label: t("routes.title"), href: "/routes" }} isNarrow more={[{ label: t("delete"), icon: "trash", isDanger: true, run: () => (isRemoving = true) }]}>
  <form class="form block block-body" onsubmit={save} novalidate>
    <FilterFields bind:name={form.name} bind:lines={form.lines} isTried={isTried && !form.url.trim() && !list.file} />
    <Field label={t("filters.url")} info={t("filters.urlHint")}>{#snippet children(field)}<input class="input mono" type="url" autocapitalize="off" autocomplete="off" spellcheck="false" {...field} bind:value={form.url} />{/snippet}</Field>
    {#if list.long}<p class="muted small">{t("filters.long", { count: list.long })}</p>{/if}
    <Problems list={task.problems} />
    <Submit {task} text={t("save")} />
  </form>
  {#if routes.length || sets.length}
    <Section title={t("sets.used")} icon="route" count={sets.length + routes.length} isFlush>
      <ul class="rows">
        {#each sets as s (s.id)}<li><a class="row" href="/routes/sets/{s.id}"><Mark icon="layers" /><span class="row-main row-title">{s.name}</span><span class="muted small">{t("rules.set")}</span><Icon name="right" /></a></li>{/each}
        {#each routes as r (r.id)}<li><a class="row" href="/routes/{r.id}"><Mark icon="route" /><span class="row-main row-title">{r.name}</span><Icon name="right" /></a></li>{/each}
      </ul>
    </Section>
  {/if}
</Page>

<Confirm bind:open={isRemoving} title={t("filters.delete", { name: list.name })} text={t("filters.deleteAbout")} task={removing} run={remove} />
