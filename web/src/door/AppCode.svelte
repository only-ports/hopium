<!-- The second factor. It can not be skipped: the login asks for it anyway. A closed tab comes back here after the password. -->
<script lang="ts">
  import type { AppSetup } from "../api.ts";
  import { call } from "../call.ts";
  import CopyLine from "../parts/CopyLine.svelte";
  import Field from "../parts/Field.svelte";
  import Problems from "../parts/Problems.svelte";
  import Qr from "../parts/Qr.svelte";
  import Submit from "../parts/Submit.svelte";
  import { router } from "../router.svelte.ts";
  import { session } from "../session.svelte.ts";
  import { Task } from "../task.svelte.ts";
  import { t } from "../words.svelte.ts";
  import Door from "./Door.svelte";

  const loading = new Task();
  const task = new Task();
  let app = $state.raw<AppSetup>();
  let code = $state("");
  let isTried = $state(false);
  const error = $derived(isTried && code.length !== 6 ? t("code.six") : "");

  void loading.run(() => call("GET /setup/app")).then((done) => {
    app = done?.value;
    // It was connected in another tab.
    if (loading.problems[0]?.code === "app-connected") void session.load();
  });

  async function save(e: SubmitEvent) {
    e.preventDefault();
    isTried = true;
    if (code.length !== 6) return;
    const done = await task.run(() => call("POST /setup/app", { body: { code } }));
    if (!done) return;
    router.replace("/");
    session.enter(done.value);
  }
</script>

<Door title={t("app.title")} about={t("app.about")}>
  <Problems list={loading.problems} />
  {#if app}
    <form class="form" onsubmit={save} novalidate>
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
      <Submit {task} text={t("app.open")} />
      <div class="stack door-lost">
        <p class="muted small">{t("app.lost")}</p>
        <CopyLine value={session.now?.commands.resetCode ?? ""} label={t("command")} />
      </div>
    </form>
  {/if}
</Door>
