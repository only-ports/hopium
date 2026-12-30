<script lang="ts">
  import { call } from "../call.ts";
  import { kept } from "../kept.svelte.ts";
  import CopyLine from "../parts/CopyLine.svelte";
  import Dialog from "../parts/Dialog.svelte";
  import Field from "../parts/Field.svelte";
  import Icon from "../parts/Icon.svelte";
  import LanguageSelect from "../parts/LanguageSelect.svelte";
  import Mark from "../parts/Mark.svelte";
  import Page from "../parts/Page.svelte";
  import Problems from "../parts/Problems.svelte";
  import ProofField from "../parts/ProofField.svelte";
  import Section from "../parts/Section.svelte";
  import Segmented from "../parts/Segmented.svelte";
  import Submit from "../parts/Submit.svelte";
  import { router } from "../router.svelte.ts";
  import { session } from "../session.svelte.ts";
  import AppDialog from "../settings/AppDialog.svelte";
  import Backups from "../settings/Backups.svelte";
  import Keys from "../settings/Keys.svelte";
  import Notices from "../settings/Notices.svelte";
  import { Task } from "../task.svelte.ts";
  import { theme, type Choice } from "../theme.svelte.ts";
  import { t, words } from "../words.svelte.ts";

  const LEAST = 10;
  const loading = new Task();
  const task = new Task();
  const settings = $derived(kept.settings);
  let dialog = $state<"password" | "spare" | "app" | "off">();
  let form = $state({ current: "", password: "", again: "", code: "" });
  let isTried = $state(false);
  let isChanged = $state(false);
  let codes = $state.raw<string[]>([]);

  async function load() {
    await loading.run(kept.readSettings);
  }
  void load();

  const errors = $derived({
    password: [...form.password].length < LEAST ? t("password.least", { count: LEAST }) : "",
    again: form.again !== form.password ? t("password.differs") : "",
  });

  function open(which: typeof dialog) {
    form = { current: "", password: "", again: "", code: "" };
    [isTried, isChanged, codes, task.problems, dialog] = [false, false, [], [], which];
  }

  if (location.hash === "#spare") {
    router.replace("/settings");
    open("spare");
  }

  async function savePassword(e: SubmitEvent) {
    e.preventDefault();
    isTried = true;
    if (errors.password || errors.again) return;
    const { current, password, code } = form;
    if (!(await task.run(() => call("POST /settings/password", { body: { current, password, code } })))) return;
    dialog = undefined;
    isChanged = true;
    await load();
  }

  async function dropCodes(e: SubmitEvent) {
    e.preventDefault();
    const done = await task.run(() => call("POST /settings/app/off", { body: { code: form.code } }));
    if (!done) return;
    session.enter(done.value);
    dialog = undefined;
    await load();
  }

  async function makeCodes(e: SubmitEvent) {
    e.preventDefault();
    const done = await task.run(() => call("POST /settings/spare-codes", { body: { code: form.code } }));
    if (!done) return;
    codes = done.value.codes;
    await load();
  }

  async function logOut(id: number) {
    if (await loading.run(() => call("POST /settings/log-out", { body: { id } }))) await load();
  }

  async function leave() {
    if (await loading.run(() => call("POST /logout"))) await session.load();
  }

  const themes = $derived([
    { value: "system", label: t("settings.system") },
    { value: "light", label: t("settings.light") },
    { value: "dark", label: t("settings.dark") },
  ] satisfies { value: Choice; label: string }[]);
</script>

{#snippet actions()}{#if !session.now?.byProxy}<button class="button secondary" type="button" onclick={leave}><Icon name="exit" />{t("settings.leave")}</button>{/if}{/snippet}

{#snippet others()}{#if (settings?.sessions.length ?? 0) > 1}<button class="button secondary" type="button" onclick={() => logOut(0)}>{t("settings.logOutOthers")}</button>{/if}{/snippet}
<Page title={t("settings.title")} {actions} isNarrow>
  <Problems list={loading.problems} />
  <Section title={t("settings.look")} icon="palette">
    <div class="form">
      <Field label={t("language")}>
        {#snippet children(field)}<LanguageSelect id={field.id} onchange={(language) => loading.run(() => call("POST /settings/language", { body: { language } }))} />{/snippet}
      </Field>
      <div class="field"><span class="field-label">{t("settings.theme")}</span><Segmented label={t("settings.theme")} options={themes} value={theme.choice} onchange={(v) => theme.choose(v)} /></div>
    </div>
  </Section>

  {#if session.now?.byProxy}
  <Section title={t("settings.login")} icon="lock"><p class="muted">{t("settings.byProxy")}</p></Section>
  {:else}
  <Section title={t("settings.login")} icon="lock" isFlush>
    <ul class="rows">
      <li class="row"><span class="row-main"><span class="row-title">{t("password.label")}</span>{#if isChanged}<span class="row-note" role="status">{t("settings.changed")}</span>{/if}</span><button class="button secondary" type="button" onclick={() => open("password")}>{t("edit")}</button></li>
      <li class="row"><span class="row-main"><span class="row-title">{t("settings.app")}</span><span class="row-note">{t(session.now?.needsCode ? "settings.appOn" : "settings.appOff")}</span></span><button class="button secondary" type="button" onclick={() => open(session.now?.needsCode ? "off" : "app")}>{t(session.now?.needsCode ? "turnOff" : "turnOn")}</button></li>
      {#if session.now?.needsCode}<li class="row"><span class="row-main"><span class="row-title">{t("settings.spare")}</span><span class="row-note">{settings?.spareCodes ? t("settings.spareLeft", { count: settings.spareCodes }) : t("settings.spareNone")}</span></span><button class="button secondary" type="button" onclick={() => open("spare")}>{t("settings.spareMake")}</button></li>{/if}
    </ul>
  </Section>

  <Section title={t("settings.browsers")} icon="user" count={settings?.sessions.length ?? 0} isFlush actions={others}>
    <ul class="rows">
      {#each settings?.sessions ?? [] as s (s.id)}
        <li class="row">
          <span class="row-main"><span class="row-title">{s.device || t("settings.unknown")}</span><span class="row-note">{s.here ? t("settings.here") : t("settings.seen", { time: words.moment(s.seen) })}</span></span>
          {#if !s.here}<button class="button quiet" type="button" aria-label="{t('settings.logOut')}: {s.device}" onclick={() => logOut(s.id)}>{t("settings.logOut")}</button>{/if}
        </li>
      {/each}
    </ul>
  </Section>

  {/if}

  {#if settings}
    <Notices {settings} onchange={load} />
    <Backups {settings} onchange={load} />
    <Keys />
  {/if}

  <div class="block flush">
    <ul class="rows">
      <li><a class="row" href="/settings/history"><Mark icon="history" /><span class="row-main"><span class="row-title">{t("versions.title")}</span><span class="row-note">{t("versions.about")}</span></span><Icon name="right" /></a></li>
      <li><a class="row" href="/settings/journal"><Mark icon="log" /><span class="row-main"><span class="row-title">{t("journal.title")}</span><span class="row-note">{t("journal.about")}</span></span><Icon name="right" /></a></li>
    </ul>
  </div>
  <p class="muted small">Hopium {session.now?.version}</p>
</Page>

<Dialog bind:open={() => dialog === "password", () => (dialog = undefined)} title={t("settings.newPassword")}>
  <form class="form" onsubmit={savePassword} novalidate>
    <input class="sr" type="text" autocomplete="username" value="owner" tabindex="-1" aria-hidden="true" readonly />
    <Field label={t("password.current")}>{#snippet children(field)}<input class="input" type="password" autocomplete="current-password" data-first {...field} bind:value={form.current} />{/snippet}</Field>
    <Field label={t("password.new")} hint={t("password.least", { count: LEAST })} error={isTried ? errors.password : ""}>{#snippet children(field)}<input class="input" type="password" autocomplete="new-password" {...field} bind:value={form.password} />{/snippet}</Field>
    <Field label={t("password.again")} error={isTried ? errors.again : ""}>{#snippet children(field)}<input class="input" type="password" autocomplete="new-password" {...field} bind:value={form.again} />{/snippet}</Field>
    {#if session.now?.needsCode}<ProofField bind:value={form.code} />{/if}
    <p class="muted small">{t("settings.passwordAbout")}</p>
    <Problems list={task.problems} />
    <Submit {task} text={t("save")} oncancel={() => (dialog = undefined)} />
  </form>
</Dialog>

<AppDialog bind:open={() => dialog === "app", () => (dialog = undefined)} ondone={() => open("spare")} />

<Dialog bind:open={() => dialog === "off", () => (dialog = undefined)} title={t("settings.appOffTitle")}>
  <form class="form" onsubmit={dropCodes} novalidate>
    <p>{t("settings.appOffAbout")}</p>
    <ProofField bind:value={form.code} isFirst />
    <Problems list={task.problems} />
    <Submit {task} text={t("turnOff")} oncancel={() => (dialog = undefined)} />
  </form>
</Dialog>

<Dialog bind:open={() => dialog === "spare", () => (dialog = undefined)} title={t("settings.spare")}>
  {#if codes.length}
    <div class="form">
      <p>{t("settings.spareKeep")}</p>
      <ul class="spare-codes mono" dir="ltr">{#each codes as code (code)}<li>{code}</li>{/each}</ul>
      <CopyLine value={codes.join(" ")} label={t("settings.spare")} />
      <div class="actions end"><button class="button primary" type="button" onclick={() => (dialog = undefined)}>{t("settings.spareKept")}</button></div>
    </div>
  {:else}
    <form class="form" onsubmit={makeCodes} novalidate>
      <p>{t("settings.spareAbout")}</p>
      <ProofField bind:value={form.code} isFirst />
      <Problems list={task.problems} />
      <Submit {task} text={t("settings.spareMake")} oncancel={() => (dialog = undefined)} />
    </form>
  {/if}
</Dialog>
