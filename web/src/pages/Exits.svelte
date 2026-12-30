<!-- The ways out of a server besides its own address. -->
<script lang="ts">
  import type { Exit, Server } from "../api.ts";
  import { call } from "../call.ts";
  import { fleet } from "../fleet.svelte.ts";
  import Actions from "../parts/Actions.svelte";
  import Callout from "../parts/Callout.svelte";
  import Confirm from "../parts/Confirm.svelte";
  import Dialog from "../parts/Dialog.svelte";
  import Field from "../parts/Field.svelte";
  import Icon from "../parts/Icon.svelte";
  import Mark from "../parts/Mark.svelte";
  import Problems from "../parts/Problems.svelte";
  import Section from "../parts/Section.svelte";
  import Submit from "../parts/Submit.svelte";
  import { Task } from "../task.svelte.ts";
  import { t } from "../words.svelte.ts";

  let { server }: { server: Server } = $props();
  const kinds: Exit["type"][] = ["socks", "http", "address"];
  const task = new Task();
  const removing = new Task();
  let isOpen = $state(false);
  let old = $state.raw<Exit>();
  let gone = $state.raw<Exit>();
  let form = $state({ name: "", type: "socks" as Exit["type"], address: "", user: "", password: "" });
  let isTried = $state(false);
  const isLocal = $derived(/^(127\.|localhost|\[::1\])/.test(form.address.trim()));

  function open(exit?: Exit) {
    old = exit;
    form = { name: exit?.name ?? "", type: exit?.type ?? "socks", address: exit?.address ?? "", user: "", password: "" };
    [isTried, task.problems, isOpen] = [false, [], true];
  }

  async function save(e: SubmitEvent) {
    e.preventDefault();
    isTried = true;
    if (!form.name.trim()) return;
    const { name, type, address, user, password } = form;
    const body = { name, type, address, login: user ? { user, password } : undefined };
    const done = await task.run(() => (old ? call("PATCH /servers/{id}/exits/{entry}", { id: server.id, entry: old.id, body }) : call("POST /servers/{id}/exits", { id: server.id, body })));
    if (!done) return;
    isOpen = false;
    await fleet.load();
  }
</script>

{#snippet add()}<button class="button secondary" type="button" onclick={() => open()}><Icon name="plus" />{t("add")}</button>{/snippet}

<Section title={t("exits.title")} icon="exit" count={server.exits.length + 1} isFlush actions={add} note={t("exits.about")}>
  <ul class="rows">
    <li class="row">
      <Mark icon="globe" />
      <span class="row-main"><span class="row-title">{t("exits.direct")}</span><span class="chips"><span class="chip mono">{server.address}</span></span></span>
      <span class="chip">{t("exits.usual")}</span>
      <span class="action-room"></span>
    </li>
    {#each server.exits as x (x.id)}
      <li class="row">
        <Mark icon={x.type === "address" ? "globe" : "link"} />
        <span class="row-main"><span class="row-title">{x.name}</span><span class="chips"><span class="chip">{t(`exits.${x.type}`)}</span><span class="chip mono">{x.address}</span></span></span>
        <Actions name={x.name} items={[{ label: t("edit"), icon: "edit", run: () => open(x) }, { label: t("delete"), icon: "trash", isDanger: true, run: () => (gone = x) }]} />
      </li>
    {/each}
  </ul>
</Section>

<Dialog bind:open={isOpen} title={old ? old.name : t("exits.add")}>
  <form class="form" onsubmit={save} novalidate>
    <Field label={t("name")} error={isTried && !form.name.trim() ? t("noName") : ""}>{#snippet children(field)}<input class="input" maxlength="60" autocomplete="off" data-first {...field} bind:value={form.name} />{/snippet}</Field>
    <Field label={t("exits.type")}>{#snippet children(field)}<select class="input select" {...field} bind:value={form.type}>{#each kinds as k (k)}<option value={k}>{t(`exits.${k}`)}</option>{/each}</select>{/snippet}</Field>
    <Field label={t(form.type === "address" ? "exits.ownAddress" : "exits.proxyAddress")}>
      {#snippet children(field)}<input class="input mono" autocapitalize="off" autocomplete="off" spellcheck="false" placeholder={form.type === "address" ? "203.0.113.20" : "127.0.0.1:1080"} {...field} bind:value={form.address} />{/snippet}
    </Field>
    {#if form.type !== "address"}
      <div class="pair even">
        <Field label={t("exits.user")}>{#snippet children(field)}<input class="input" autocapitalize="off" autocomplete="off" spellcheck="false" {...field} bind:value={form.user} />{/snippet}</Field>
        <Field label={t("exits.password")}>{#snippet children(field)}<input class="input" type="password" autocomplete="new-password" {...field} bind:value={form.password} />{/snippet}</Field>
      </div>
      {#if old?.hasLogin}<p class="muted small">{t("exits.loginKept")}</p>{/if}
      {#if form.type === "http"}<Callout>{t("exits.httpAbout")}</Callout>{/if}
      {#if form.address.trim() && !isLocal}<Callout level="warning">{t("exits.remote")}</Callout>{/if}
    {/if}
    <Problems list={task.problems} />
    <Submit {task} text={t("save")} oncancel={() => (isOpen = false)} />
  </form>
</Dialog>

<Confirm bind:open={() => !!gone, () => (gone = undefined)} title={t("exits.delete", { name: gone?.name ?? "" })} text={t("exits.deleteAbout")} task={removing} run={async () => { await call("DELETE /servers/{id}/exits/{entry}", { id: server.id, entry: gone!.id }); await fleet.load(); }} />
