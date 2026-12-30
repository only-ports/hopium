<!-- Who tells the owner that something has happened, and about what. -->
<script lang="ts">
  import type { Settings } from "../api.ts";
  import { call } from "../call.ts";
  import CopyLine from "../parts/CopyLine.svelte";
  import Dialog from "../parts/Dialog.svelte";
  import Field from "../parts/Field.svelte";
  import Icon from "../parts/Icon.svelte";
  import Picks from "../parts/Picks.svelte";
  import Problems from "../parts/Problems.svelte";
  import Section from "../parts/Section.svelte";
  import Submit from "../parts/Submit.svelte";
  import { Task } from "../task.svelte.ts";
  import { toasts } from "../toasts.svelte.ts";
  import { t } from "../words.svelte.ts";

  let { settings, onchange }: { settings: Settings; onchange: () => Promise<void> } = $props();
  const task = new Task();
  const testing = new Task();
  let dialog = $state<"telegram" | "webhook">();
  let token = $state("");
  let url = $state("");
  let secret = $state("");
  const kinds = $derived((["servers", "access", "traffic", "lists", "login"] as const).map((id) => ({ id, name: t(`notices.${id}`) })));

  function open(which: "telegram" | "webhook") {
    [token, url, secret, task.problems, dialog] = ["", settings.webhook, "", [], which];
  }

  async function connect(e: SubmitEvent) {
    e.preventDefault();
    if (!(await task.run(() => call("POST /settings/telegram", { body: { token } })))) return;
    dialog = undefined;
    await onchange();
  }

  async function hook(e: SubmitEvent) {
    e.preventDefault();
    const done = await task.run(() => call("POST /settings/webhook", { body: { url } }));
    if (!done) return;
    secret = done.value.secret;
    if (!secret) dialog = undefined;
    await onchange();
  }

  async function off(which: "telegram" | "webhook") {
    await testing.run(() => (which === "telegram" ? call("POST /settings/telegram", { body: { token: "" } }) : call("POST /settings/webhook", { body: { url: "" } })));
    await onchange();
  }

  async function test() {
    if (await testing.run(() => call("POST /settings/test"))) toasts.show(t("notices.sent"));
  }
</script>

{#snippet actions()}{#if settings.telegram || settings.webhook}<button class="button secondary" type="button" disabled={testing.busy} aria-busy={testing.busy} onclick={test}>{#if testing.busy}<Icon name="loader" />{/if}{t("notices.test")}</button>{/if}{/snippet}

<Section title={t("notices.title")} icon="bell" isFlush {actions}>
  <ul class="rows">
    <li class="row"><span class="row-main"><span class="row-title">{t("notices.telegram")}</span><span class="row-note">{settings.telegram ? t("notices.telegramOn", { name: settings.telegram }) : t("notices.telegramOff")}</span></span>
      {#if settings.telegram}<button class="button quiet" type="button" onclick={() => off("telegram")}>{t("notices.disconnect")}</button>{:else}<button class="button secondary" type="button" onclick={() => open("telegram")}>{t("notices.connect")}</button>{/if}</li>
    <li class="row"><span class="row-main"><span class="row-title">{t("notices.webhook")}</span><span class="row-note">{settings.webhook || t("notices.webhookOff")}</span></span>
      {#if settings.webhook}<button class="button quiet" type="button" onclick={() => off("webhook")}>{t("notices.disconnect")}</button>{:else}<button class="button secondary" type="button" onclick={() => open("webhook")}>{t("notices.connect")}</button>{/if}</li>
    {#if settings.telegram || settings.webhook}
      <li class="row"><Picks label={t("notices.what")} options={kinds} chosen={settings.notices} onchange={(notices) => testing.run(() => call("POST /settings/notices", { body: { notices } })).then(onchange)} /></li>
    {/if}
  </ul>
</Section>
<Problems list={testing.problems} />

<Dialog bind:open={() => dialog === "telegram", () => (dialog = undefined)} title={t("notices.telegram")}>
  <form class="form" onsubmit={connect} novalidate>
    <ol class="hints numbered"><li>{t("notices.one")}</li><li>{t("notices.two")}</li></ol>
    <Field label={t("notices.token")} hint={t("notices.tokenHint")}>{#snippet children(field)}<input class="input mono" type="password" autocomplete="off" spellcheck="false" data-first {...field} bind:value={token} />{/snippet}</Field>
    <Problems list={task.problems} />
    <Submit {task} text={t("notices.connect")} oncancel={() => (dialog = undefined)} />
  </form>
</Dialog>

<Dialog bind:open={() => dialog === "webhook", () => (dialog = undefined)} title={t("notices.webhook")}>
  {#if secret}
    <div class="form"><p>{t("notices.secret")}</p><CopyLine value={secret} label={t("notices.webhook")} /><div class="actions end"><button class="button primary" type="button" onclick={() => (dialog = undefined)}>{t("close")}</button></div></div>
  {:else}
    <form class="form" onsubmit={hook} novalidate>
      <Field label={t("notices.webhookUrl")}>{#snippet children(field)}<input class="input mono" type="url" autocapitalize="off" autocomplete="off" spellcheck="false" data-first {...field} bind:value={url} />{/snippet}</Field>
      <Problems list={task.problems} />
      <Submit {task} text={t("notices.connect")} oncancel={() => (dialog = undefined)} />
    </form>
  {/if}
</Dialog>
