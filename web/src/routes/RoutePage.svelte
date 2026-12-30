<!-- One route: its servers, where a site would go, its rules and who has it. -->
<script lang="ts">
  import type { Found, RouteEdit } from "../api.ts";
  import { call } from "../call.ts";
  import { fleet } from "../fleet.svelte.ts";
  import Callout from "../parts/Callout.svelte";
  import Confirm from "../parts/Confirm.svelte";
  import Icon from "../parts/Icon.svelte";
  import Mark from "../parts/Mark.svelte";
  import Page from "../parts/Page.svelte";
  import Problems from "../parts/Problems.svelte";
  import Rename from "../parts/Rename.svelte";
  import Section from "../parts/Section.svelte";
  import Status from "../parts/Status.svelte";
  import { router } from "../router.svelte.ts";
  import { Task } from "../task.svelte.ts";
  import { toasts } from "../toasts.svelte.ts";
  import { t } from "../words.svelte.ts";
  import Chain from "./Chain.svelte";
  import Rules from "./Rules.svelte";
  import { nameOf } from "./target.ts";
  import Where from "./Where.svelte";

  let { id }: { id: string } = $props();
  const route = $derived(fleet.state!.routes.find((r) => r.id === id)!);
  const groups = $derived(fleet.state!.groups.filter((g) => g.routes.includes(id)));
  const people = $derived(fleet.profiles.filter((p) => p.ownRoutes && p.routes.includes(id)));
  const task = new Task();
  const removing = new Task();
  let found = $state.raw<Found>();
  let isRenaming = $state(false);
  let isRemoving = $state(false);

  /** What is on the page goes to the panel at once, servers get it together with all other changes. */
  async function save(body: RouteEdit) {
    const done = await task.run(() => call("PATCH /routes/{id}", { id, body }));
    await fleet.load();
    return !!done;
  }

  async function place(places: string[][], removed?: string) {
    const { places: before, rules, rest } = route;
    // Rules that send sites out at a server that leaves would lead nowhere.
    const isGone = (x: typeof rest) => removed !== undefined && (x.leave === removed || !!fleet.server(removed)?.exits.some((e) => e.id === x.exit));
    const block = { block: true, leave: "", exit: "" };
    const body: RouteEdit = { places };
    if (rules.some((r) => !r.set && isGone(r.target))) body.rules = rules.map((r) => (!r.set && isGone(r.target) ? { ...r, target: block } : r));
    if (isGone(rest)) body.rest = block;
    if ((await save(body)) && removed) toasts.show(t("chain.removed", { name: nameOf(removed) }), () => void save({ places: before, rules, rest }));
  }

  async function remove() {
    await call("DELETE /routes/{id}", { id });
    router.replace("/routes");
    await fleet.load();
  }
</script>

{#snippet status()}{#if route.off}<Status health={{ level: "off", text: "isOff" }} />{/if}{/snippet}

<Page
  title={route.name}
  back={{ label: t("routes.title"), href: "/routes" }}
  {status}
  onrename={() => (isRenaming = true)}
  more={[
    { label: t(route.off ? "turnOn" : "turnOff"), icon: "power", run: () => void save({ off: !route.off }) },
    { label: t("delete"), icon: "trash", isDanger: true, run: () => (isRemoving = true) },
  ]}
>
  <Problems list={task.problems} />
  {#if route.off}<Callout level="warning">{t("routes.offAbout")}</Callout>{/if}
  <Section title={t("chain.title")} icon="route" info={route.places.some((p) => p.length > 1) ? t("chain.about") : undefined}><Chain {route} {found} onchange={place} /></Section>
  <Where {route} bind:found />
  <Rules rules={route.rules} {route} {found} onchange={(rules) => save({ rules })} onrest={(rest) => save({ rest })} />
  <Section title={t("routes.has")} icon="people" count={groups.length + people.length} isFlush>
    <ul class="rows">
      {#each groups as g (g.id)}<li><a class="row" href="/access/groups/{g.id}"><Mark icon="people" /><span class="row-main row-title">{g.name}</span><span class="muted small">{t("groups.people", { count: fleet.profiles.filter((p) => p.group === g.id && !p.ownRoutes).length })}</span><Icon name="right" /></a></li>{/each}
      {#each people as p (p.id)}<li><a class="row" href="/access/{p.id}"><Mark icon="user" /><span class="row-main row-title">{p.name}</span><span class="muted small">{t("routes.own")}</span><Icon name="right" /></a></li>{/each}
      {#if !groups.length && !people.length}<li class="row muted">{t("routes.nobody")}</li>{/if}
    </ul>
  </Section>
</Page>

<Rename bind:open={isRenaming} name={route.name} save={(name) => call("PATCH /routes/{id}", { id, body: { name } })} />
<Confirm bind:open={isRemoving} title={t("routes.delete", { name: route.name })} text={t("routes.deleteAbout")} task={removing} run={remove} />
