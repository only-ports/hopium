<!-- One set of rules and the routes that have it. -->
<script lang="ts">
  import { call } from "../call.ts";
  import { fleet } from "../fleet.svelte.ts";
  import Confirm from "../parts/Confirm.svelte";
  import Icon from "../parts/Icon.svelte";
  import Page from "../parts/Page.svelte";
  import Problems from "../parts/Problems.svelte";
  import Rename from "../parts/Rename.svelte";
  import Section from "../parts/Section.svelte";
  import { router } from "../router.svelte.ts";
  import { Task } from "../task.svelte.ts";
  import { t } from "../words.svelte.ts";
  import Rules from "./Rules.svelte";
  import { pathOf, routesWith } from "./target.ts";

  let { id }: { id: string } = $props();
  const set = $derived(fleet.state!.ruleSets.find((s) => s.id === id)!);
  const routes = $derived(routesWith((r) => r.set === id));
  const task = new Task();
  const removing = new Task();
  let isRenaming = $state(false);
  let isRemoving = $state(false);

  async function remove() {
    await call("DELETE /rule-sets/{id}", { id });
    router.replace("/routes");
    await fleet.load();
  }
</script>

{#snippet actions()}<button class="button secondary" type="button" onclick={() => (isRenaming = true)}><Icon name="edit" />{t("rename")}</button>{/snippet}

<Page title={set.name} back={{ label: t("routes.title"), href: "/routes" }} {actions}>
  <p class="muted">{t("sets.about")}</p>
  <Problems list={task.problems} />
  <Rules rules={set.rules} onchange={async (rules) => { await task.run(() => call("PATCH /rule-sets/{id}", { id, body: { rules } })); await fleet.load(); }} />
  {#if routes.length}
    <Section title={t("routes.title")} isFlush>
      <ul class="rows">{#each routes as r (r.id)}<li><a class="row" href="/routes/{r.id}"><span class="row-main"><span class="row-title">{r.name}</span><span class="row-note">{pathOf(r)}</span></span><Icon name="right" /></a></li>{/each}</ul>
    </Section>
  {/if}
  <div class="actions"><button class="button danger" type="button" onclick={() => (isRemoving = true)}>{t("delete")}</button></div>
</Page>

<Rename bind:open={isRenaming} name={set.name} save={(name) => call("PATCH /rule-sets/{id}", { id, body: { name } })} />
<Confirm bind:open={isRemoving} title={t("sets.delete", { name: set.name })} text={t("sets.deleteAbout")} task={removing} run={remove} />
