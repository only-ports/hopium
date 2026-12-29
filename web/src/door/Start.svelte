<!-- The first page of a new panel: the code proves that this is the owner of the machine. -->
<script lang="ts">
  import { call } from "../call.ts";
  import CopyLine from "../parts/CopyLine.svelte";
  import Field from "../parts/Field.svelte";
  import Problems from "../parts/Problems.svelte";
  import Submit from "../parts/Submit.svelte";
  import { session } from "../session.svelte.ts";
  import { Task } from "../task.svelte.ts";
  import { t, words } from "../words.svelte.ts";
  import Door from "./Door.svelte";

  const LEAST = 10;
  const task = new Task();
  let code = $state("");
  let password = $state("");
  let again = $state("");
  let isTried = $state(false);
  let form: HTMLFormElement;

  const errors = $derived({
    code: code.length < 9 ? t("start.noCode") : "",
    password: [...password].length < LEAST ? t("password.least", { count: LEAST }) : "",
    again: again !== password ? t("password.differs") : "",
  });
  const shown = $derived(isTried ? errors : { code: "", password: "", again: "" });

  /** "k7qm4xtd" -> "K7QM-4XTD" */
  function asCode(typed: string) {
    const letters = typed.toUpperCase().replace(/[^A-Z0-9]/g, "").slice(0, 8);
    return letters.length > 4 ? `${letters.slice(0, 4)}-${letters.slice(4)}` : letters;
  }

  async function save(e: SubmitEvent) {
    e.preventDefault();
    isTried = true;
    if (Object.values(errors).some(Boolean)) {
      requestAnimationFrame(() => form.querySelector<HTMLElement>("[aria-invalid=true]")?.focus());
      return;
    }
    const done = await task.run(() => call("POST /setup/password", { body: { code, password, language: words.language } }));
    if (done) session.enter(done.value);
    // Somebody else was faster: there is a login now.
    else if (task.problems[0]?.code === "owner-exists") await session.load();
  }
</script>

<Door title={t("start.title")} about={t("start.about")}>
  <form class="form" bind:this={form} onsubmit={save} novalidate>
    <div class="stack">
      <Field label={t("start.code")} error={shown.code}>
        {#snippet children(field)}<input class="input mono code" {...field} autocomplete="one-time-code" autocapitalize="characters" spellcheck="false" placeholder="XXXX-XXXX" bind:value={() => code, (typed) => (code = asCode(typed))} />{/snippet}
      </Field>
      <p class="muted small">{t("start.codeHint")}</p>
      <CopyLine value={session.now?.commands.code ?? ""} label={t("command")} />
    </div>
    <!-- One owner, no login name: a password manager still wants something to save the password under. -->
    <input class="sr" type="text" autocomplete="username" value="owner" tabindex="-1" aria-hidden="true" readonly />
    <Field label={t("password.new")} hint={t("password.least", { count: LEAST })} error={shown.password}>
      {#snippet children(field)}<input class="input" type="password" autocomplete="new-password" {...field} bind:value={password} />{/snippet}
    </Field>
    <Field label={t("password.again")} error={shown.again}>
      {#snippet children(field)}<input class="input" type="password" autocomplete="new-password" {...field} bind:value={again} />{/snippet}
    </Field>
    <Problems list={task.problems} />
    <Submit {task} text={t("next")} />
  </form>
</Door>
