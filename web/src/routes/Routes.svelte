<!-- Routes, and what their rules are made of. -->
<script lang="ts">
  import { call } from "../call.ts";
  import { fleet, healthOf } from "../fleet.svelte.ts";
  import NoServers from "../pages/NoServers.svelte";
  import Dialog from "../parts/Dialog.svelte";
  import Field from "../parts/Field.svelte";
  import Icon from "../parts/Icon.svelte";
  import Page from "../parts/Page.svelte";
  import Picks from "../parts/Picks.svelte";
  import Problems from "../parts/Problems.svelte";
  import Section from "../parts/Section.svelte";
  import Submit from "../parts/Submit.svelte";
  import { router } from "../router.svelte.ts";
  import { Task } from "../task.svelte.ts";
  import { t } from "../words.svelte.ts";
  import FilterFields from "./FilterFields.svelte";
  import { pathOf, routesWith } from "./target.ts";

  const task = new Task();
  const known = $derived(fleet.state!);
  const groups = $derived(known.groups);
  let dialog = $state<"route" | "list" | "set">();
  let form = $state({ name: "", server: "", groups: [] as string[], lines: "" });
  let isTried = $state(false);

  function open(which: typeof dialog) {
    form = { name: "", server: fleet.servers.find((s) => healthOf(s).level === "good")?.id ?? fleet.servers[0]?.id ?? "", groups: groups.map((g) => g.id), lines: "" };
    [isTried, task.problems, dialog] = [false, [], which];
  }

  async function add(e: SubmitEvent) {
    e.preventDefault();
    isTried = true;
    const name = form.name.trim();
    const lines = form.lines.split("\n").filter((l) => l.trim());
    if (!name || (dialog === "list" && !lines.length)) return;
    const done = await task.run(() => {
      if (dialog === "route") return call("POST /routes", { body: { name, places: [[form.server]], groups: form.groups } });
      if (dialog === "list") return call("POST /filters", { body: { name, lines } });
      return call("POST /rule-sets", { body: { name, rules: [] } });
    });
    if (!done) return;
    const folder = { route: "", list: "lists/", set: "sets/" }[dialog!];
    await fleet.load();
    router.go(`/routes/${folder}${done.value.id}`);
  }
</script>

{#snippet addRoute()}<button class="button primary" type="button" onclick={() => open("route")}><Icon name="plus" />{t("routes.add")}</button>{/snippet}
{#snippet addList()}<button class="button quiet" type="button" onclick={() => open("list")}><Icon name="plus" />{t("add")}</button>{/snippet}
{#snippet addSet()}<button class="button quiet" type="button" onclick={() => open("set")}><Icon name="plus" />{t("add")}</button>{/snippet}

<Page title={t("routes.title")} actions={fleet.servers.length ? addRoute : undefined}>
  {#if !fleet.servers.length}<NoServers />{:else}
    {#if known.routes.length}
      <div class="block flush">
        <ul class="rows">
          {#each known.routes as route (route.id)}
            <li><a class="row" href="/routes/{route.id}">
              <span class="row-main"><span class="row-title">{route.name}</span><span class="row-note">{pathOf(route)}</span></span>
              {#if route.rules.length}<span class="tag">{t("rules.count", { count: route.rules.length })}</span>{/if}
              {#if route.off}<span class="status off"><span class="dot"></span>{t("isOff")}</span>{/if}
              <Icon name="right" />
            </a></li>
          {/each}
        </ul>
      </div>
    {:else}<div class="empty"><h2 class="empty-title">{t("routes.none")}</h2><p class="muted">{t("routes.noneText")}</p></div>{/if}

    <Section title={t("filters.title")} isFlush actions={addList}>
      <ul class="rows">
        {#each known.filters as f (f.id)}
          {const used = $derived(routesWith((r) => r.filter === f.id).length + known.ruleSets.filter((s) => s.rules.some((r) => r.filter === f.id)).length)}
          <li><a class="row" href="/routes/lists/{f.id}">
            <span class="row-main"><span class="row-title">{f.name}</span><span class="row-note">{f.lines.slice(0, 3).join(", ") || f.url || f.file}</span></span>
            {#if !used}<span class="muted small">{t("filters.unused")}</span>{/if}
            <span class="tag">{t("filters.count", { count: f.lines.length + f.long })}</span><Icon name="right" />
          </a></li>
        {:else}<li class="row muted">{t("filters.none")}</li>{/each}
      </ul>
    </Section>
    <Section title={t("sets.title")} isFlush actions={addSet}>
      <ul class="rows">
        {#each known.ruleSets as s (s.id)}
          <li><a class="row" href="/routes/sets/{s.id}"><span class="row-main row-title">{s.name}</span><span class="tag">{t("rules.count", { count: s.rules.length })}</span><Icon name="right" /></a></li>
        {:else}<li class="row muted">{t("sets.none")}</li>{/each}
      </ul>
    </Section>
  {/if}
</Page>

<Dialog bind:open={() => !!dialog, () => (dialog = undefined)} title={dialog === "list" ? t("filters.add") : dialog === "set" ? t("sets.add") : t("routes.add")}>
  <form class="form" onsubmit={add} novalidate>
    {#if dialog === "list"}
      <FilterFields bind:name={form.name} bind:lines={form.lines} {isTried} />
    {:else}
      <Field label={t("name")} hint={dialog === "route" ? t("routes.nameHint") : ""} error={isTried && !form.name.trim() ? t("noName") : ""}>
        {#snippet children(field)}<input class="input" maxlength="60" autocomplete="off" data-first {...field} bind:value={form.name} />{/snippet}
      </Field>
    {/if}
    {#if dialog === "route"}
      <Field label={t("routes.start")} hint={t("routes.startHint")}>
        {#snippet children(field)}<select class="input select" {...field} bind:value={form.server}>{#each fleet.servers as s (s.id)}<option value={s.id}>{s.name}</option>{/each}</select>{/snippet}
      </Field>
      {#if groups.length}<Picks label={t("routes.groups")} options={groups} bind:chosen={form.groups} />{/if}
    {/if}
    <Problems list={task.problems} />
    <Submit {task} text={t("add")} oncancel={() => (dialog = undefined)} />
  </form>
</Dialog>
