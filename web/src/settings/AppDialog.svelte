<!-- Turns codes from an app on. From then on the login asks for one after the password. -->
<script lang="ts">
  import { untrack } from "svelte";
  import type { AppSetup } from "../api.ts";
  import { call } from "../call.ts";
  import CopyLine from "../parts/CopyLine.svelte";
  import Dialog from "../parts/Dialog.svelte";
  import Field from "../parts/Field.svelte";
  import Problems from "../parts/Problems.svelte";
  import Qr from "../parts/Qr.svelte";
  import Submit from "../parts/Submit.svelte";
  import { session } from "../session.svelte.ts";
  import { Task } from "../task.svelte.ts";
  import { t } from "../words.svelte.ts";

  let { open = $bindable(), ondone }: { open: boolean; ondone: () => void } = $props();
  const loading = new Task();
  const task = new Task();
  let app = $state.raw<AppSetup>();
  let code = $state("");
  let isTried = $state(false);
  const error = $derived(isTried && code.length !== 6 ? t("code.six") : "");
  /** Codes depend on the time, half a minute is already too much. */
  const isClockWrong = $derived(Math.abs(session.ahead) > 30);

  $effect(() => {
    if (open) untrack(begin);
  });

  function begin() {
    [code, isTried, app, task.problems] = ["", false, undefined, []];
    void loading.run(() => call("GET /settings/app")).then((done) => {
      app = done?.value;
    });
  }

  async function save(e: SubmitEvent) {
    e.preventDefault();
    isTried = true;
    if (code.length !== 6) return;
    const done = await task.run(() => call("POST /settings/app", { body: { code } }));
    if (!done) return;
    session.enter(done.value);
    open = false;
    ondone();
  }
</script>

<Dialog bind:open title={t("app.title")}>
  <Problems list={loading.problems} />
  {#if app}
    <form class="form" onsubmit={save} novalidate>
      <p>{t("app.about")}</p>
      {#if isClockWrong}<p class="field-error">{t("door.clock", { count: Math.abs(session.ahead) })}</p>{/if}
      <div class="stack">
        <Qr code={app.qr} label={t("app.qr")} />
        <p class="muted small">{t("app.noCamera")}</p>
        <!-- Typed by hand, so all of it is seen. -->
        <CopyLine value={app.secret.replace(/(.{4})(?=.)/g, "$1 ")} label={t("app.key")} isTall />
      </div>
      <Field label={t("code.label")} {error}>
        {#snippet children(field)}<input class="input mono code" {...field} autocomplete="one-time-code" inputmode="numeric" placeholder="000000" bind:value={() => code, (typed) => (code = typed.replace(/\D/g, "").slice(0, 6))} />{/snippet}
      </Field>
      <Problems list={task.problems} />
      <Submit {task} text={t("app.turnOn")} oncancel={() => (open = false)} />
    </form>
  {/if}
</Dialog>
