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
  let form = $state<HTMLFormElement>();
  let isBack = $state(false);
  let files = $state<FileList>();

  const errors = $derived({
    code: code.length < 9 ? t("start.noCode") : "",
    password: [...password].length < LEAST ? t("password.least", { count: LEAST }) : "",
    again: again !== password ? t("password.differs") : "",
  });
  const shown = $derived(isTried ? errors : { code: "", password: "", again: "" });
  const noFile = $derived(isTried && !files?.length ? t("backups.noFile") : "");

  function turn() {
    [isBack, isTried, password, again, task.problems] = [!isBack, false, "", "", []];
  }

  /** In base64, as the panel takes it. */
  const read = (file: File) =>
    new Promise<string>((done, fail) => {
      const reader = new FileReader();
      reader.onload = () => done(String(reader.result).split(",")[1] ?? "");
      reader.onerror = () => fail(reader.error);
      reader.readAsDataURL(file);
    });

  async function restore(e: SubmitEvent) {
    e.preventDefault();
    isTried = true;
    if (errors.code || !files?.length) return;
    const [file] = files;
    if (await task.run(async () => call("POST /setup/restore", { body: { code, password, data: await read(file) } }))) await session.load();
  }

  /** "k7qm4xtd" -> "K7QM-4XTD" */
  function asCode(typed: string) {
    const letters = typed.toUpperCase().replace(/[^A-Z0-9]/g, "").slice(0, 8);
    return letters.length > 4 ? `${letters.slice(0, 4)}-${letters.slice(4)}` : letters;
  }

  async function save(e: SubmitEvent) {
    e.preventDefault();
    isTried = true;
    if (Object.values(errors).some(Boolean)) {
      requestAnimationFrame(() => form?.querySelector<HTMLElement>("[aria-invalid=true]")?.focus());
      return;
    }
    const done = await task.run(() => call("POST /setup/password", { body: { code, password, language: words.language } }));
    if (done) session.enter(done.value);
    // Somebody else was faster: there is a login now.
    else if (task.problems[0]?.code === "owner-exists") await session.load();
  }
</script>

{#snippet proof()}
  <div class="stack">
    <Field label={t("start.code")} error={shown.code}>
      {#snippet children(field)}<input class="input mono code" {...field} autocomplete="one-time-code" autocapitalize="characters" spellcheck="false" placeholder="XXXX-XXXX" bind:value={() => code, (typed) => (code = asCode(typed))} />{/snippet}
    </Field>
    <p class="muted small">{t("start.codeHint")}</p>
    <CopyLine value={session.now?.commands.code ?? ""} label={t("command")} />
  </div>
{/snippet}

{#if isBack}
<Door title={t("backups.restoreTitle")} about={t("backups.restoreAbout")}>
  <form class="form" onsubmit={restore} novalidate>
    {@render proof()}
    <Field label={t("backups.file")} error={noFile}>{#snippet children(field)}<input class="input file" type="file" accept=".age" {...field} bind:files />{/snippet}</Field>
    <Field label={t("backups.password")}>{#snippet children(field)}<input class="input" type="password" autocomplete="off" {...field} bind:value={password} />{/snippet}</Field>
    <Problems list={task.problems} />
    <Submit {task} text={t("backups.do")} />
  </form>
  <button class="link-button" type="button" onclick={turn}>{t("backups.fresh")}</button>
</Door>
{:else}
<Door title={t("start.title")} about={t("start.about")}>
  <form class="form" bind:this={form} onsubmit={save} novalidate>
    {@render proof()}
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
  <button class="link-button" type="button" onclick={turn}>{t("backups.restore")}</button>
</Door>
{/if}
