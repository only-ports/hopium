<!-- Who may connect. -->
<script lang="ts">
  import ProfileRows from "../access/ProfileRows.svelte";
  import { call } from "../call.ts";
  import { fleet } from "../fleet.svelte.ts";
  import Dialog from "../parts/Dialog.svelte";
  import Field from "../parts/Field.svelte";
  import Icon from "../parts/Icon.svelte";
  import LimitField from "../parts/LimitField.svelte";
  import Page from "../parts/Page.svelte";
  import Picks from "../parts/Picks.svelte";
  import Problems from "../parts/Problems.svelte";
  import Section from "../parts/Section.svelte";
  import Submit from "../parts/Submit.svelte";
  import Usage from "../parts/Usage.svelte";
  import { router } from "../router.svelte.ts";
  import { Task } from "../task.svelte.ts";
  import { writeLimit, type Limit } from "../units.ts";
  import { t } from "../words.svelte.ts";
  import NoServers from "./NoServers.svelte";

  const task = new Task();
  const groups = $derived(fleet.state?.groups ?? []);
  const alone = $derived(fleet.profiles.filter((p) => !p.group));
  const isFirst = $derived(!fleet.profiles.length);
  let isOpen = $state(false);
  let name = $state("");
  let group = $state("");
  let until = $state("");
  let limit = $state<Limit>({ amount: "", per: "none" });
  let isTried = $state(false);
  const adding = new Task();
  let isGroupOpen = $state(false);
  let groupName = $state("");
  let groupRoutes = $state<string[]>([]);

  function open(to = groups[0].id) {
    [name, group, until, limit, isTried, task.problems] = [isFirst ? t("names.me") : "", to, "", { amount: "", per: "none" }, false, []];
    isOpen = true;
  }

  function openGroup() {
    [groupName, groupRoutes, isTried, adding.problems, isGroupOpen] = ["", fleet.state!.routes.map((r) => r.id), false, [], true];
  }

  async function addGroup(e: SubmitEvent) {
    e.preventDefault();
    isTried = true;
    if (!groupName.trim()) return;
    const done = await adding.run(() => call("POST /groups", { body: { name: groupName, routes: groupRoutes } }));
    if (!done) return;
    await fleet.load();
    router.go(`/access/groups/${done.value.id}`);
  }

  async function add(e: SubmitEvent) {
    e.preventDefault();
    isTried = true;
    const traffic = writeLimit(limit);
    if (!name.trim() || traffic === undefined) return;
    const isMine = isFirst;
    const done = await task.run(() => call("POST /profiles", { body: { name: name.trim(), group, until, traffic } }));
    if (!done) return;
    await fleet.load();
    // The first one is for the owner, there is a phone to connect. Others get a link.
    router.go(`/${isMine ? "phone" : "access"}/${done.value.id}`);
  }
</script>

{#snippet give()}{#if !isFirst}<button class="button secondary" type="button" onclick={openGroup}><Icon name="plus" />{t("groups.add")}</button>{/if}<button class="button primary" type="button" onclick={() => open()}><Icon name="plus" />{t("access.give")}</button>{/snippet}

<Page title={t("access.title")} actions={isFirst ? undefined : give}>
  {#if !groups.length}<NoServers />
  {:else if isFirst}
    <div class="empty">
      <h2 class="empty-title">{t("access.none")}</h2>
      <p class="muted">{t("access.noneText")}</p>
      {@render give()}
    </div>
  {:else}
    {#each groups as g (g.id)}
      {const people = $derived(fleet.profiles.filter((p) => p.group === g.id))}
      <section class="block flush">
        <header class="block-header">
          <a class="block-link" href="/access/groups/{g.id}"><h2 class="block-title">{g.name}</h2>{#if g.off}<span class="status off"><span class="dot"></span>{t("isOff")}</span>{/if}<Icon name="right" /></a>
          {#if g.limit}<Usage used={g.used} limit={g.limit} />{/if}
        </header>
        {#if people.length}<ProfileRows {people} />{:else}<p class="row muted">{t("groups.empty")}</p>{/if}
      </section>
    {/each}
    {#if alone.length}<Section title={t("groups.none")} isFlush><ProfileRows people={alone} /></Section>{/if}
  {/if}
</Page>

<Dialog bind:open={isOpen} title={t("access.give")}>
  <form class="form" onsubmit={add} novalidate>
    <Field label={t("access.name")} hint={t("access.nameHint")} error={isTried && !name.trim() ? t("access.noName") : ""}>
      {#snippet children(field)}<input class="input" maxlength="60" autocomplete="off" data-first {...field} bind:value={name} />{/snippet}
    </Field>
    {#if groups.length > 1}
      <Field label={t("access.group")}>
        {#snippet children(field)}<select class="input select" {...field} bind:value={group}>{#each groups as g (g.id)}<option value={g.id}>{g.name}</option>{/each}</select>{/snippet}
      </Field>
    {/if}
    <Field label={t("access.lastDay")} hint={t("access.lastDayHint")}>
      {#snippet children(field)}<input class="input date" type="date" {...field} bind:value={until} />{/snippet}
    </Field>
    <LimitField bind:value={limit} error={isTried && writeLimit(limit) === undefined ? t("limit.wrong") : ""} />
    <Problems list={task.problems} />
    <Submit {task} text={t("access.give")} oncancel={() => (isOpen = false)} />
  </form>
</Dialog>

<Dialog bind:open={isGroupOpen} title={t("groups.add")}>
  <form class="form" onsubmit={addGroup} novalidate>
    <p class="muted">{t("groups.about")}</p>
    <Field label={t("name")} error={isTried && !groupName.trim() ? t("noName") : ""}>{#snippet children(field)}<input class="input" maxlength="60" autocomplete="off" data-first {...field} bind:value={groupName} />{/snippet}</Field>
    {#if fleet.state?.routes.length}<Picks label={t("groups.routes")} options={fleet.state.routes} bind:chosen={groupRoutes} />{/if}
    <Problems list={adding.problems} />
    <Submit task={adding} text={t("add")} oncancel={() => (isGroupOpen = false)} />
  </form>
</Dialog>
