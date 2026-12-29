<script lang="ts">
  import { call } from "../call.ts";
  import CopyLine from "../parts/CopyLine.svelte";
  import Field from "../parts/Field.svelte";
  import Problems from "../parts/Problems.svelte";
  import Submit from "../parts/Submit.svelte";
  import { session } from "../session.svelte.ts";
  import { Task } from "../task.svelte.ts";
  import { t } from "../words.svelte.ts";
  import Door from "./Door.svelte";

  const task = new Task();
  let password = $state("");
  let code = $state("");
  let isTried = $state(false);
  /** Until an app was connected the password alone leads to the page that connects it. */
  const needsCode = $derived(session.now?.needsCode ?? true);

  async function enter(e: SubmitEvent) {
    e.preventDefault();
    isTried = true;
    if (!password || (needsCode && !code.trim())) return;
    const done = await task.run(() => call("POST /login", { body: { password, code } }));
    if (done) session.enter(done.value);
    else code = "";
  }
</script>

<Door title={t("login.title")}>
  <form class="form" onsubmit={enter} novalidate>
    <input class="sr" type="text" autocomplete="username" value="owner" tabindex="-1" aria-hidden="true" readonly />
    <Field label={t("password.label")} error={isTried && !password ? t("password.empty") : ""}>
      {#snippet children(field)}<!-- svelte-ignore a11y_autofocus --><input class="input" type="password" autocomplete="current-password" autofocus {...field} bind:value={password} />{/snippet}
    </Field>
    {#if needsCode}
      <Field label={t("code.label")} error={isTried && !code && !task.problems.length ? t("code.sixOrSpare") : ""}>
        {#snippet children(field)}<input class="input mono code" autocomplete="one-time-code" autocapitalize="off" spellcheck="false" {...field} bind:value={code} />{/snippet}
      </Field>
    {/if}
    <Problems list={task.problems} />
    <Submit {task} text={t("login.enter")} />
  </form>
  <details class="door-lost">
    <summary class="link">{t("login.lost")}</summary>
    <div class="stack">
      <p class="muted small">{t("login.lostPhone")}</p>
      <CopyLine value={session.now?.commands.resetCode ?? ""} label={t("command")} />
      <p class="muted small">{t("login.lostPassword")}</p>
      <CopyLine value={session.now?.commands.resetPassword ?? ""} label={t("command")} />
    </div>
  </details>
</Door>
