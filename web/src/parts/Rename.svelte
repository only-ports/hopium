<script lang="ts">
  import { untrack } from "svelte";
  import { fleet } from "../fleet.svelte.ts";
  import { Task } from "../task.svelte.ts";
  import { t } from "../words.svelte.ts";
  import Dialog from "./Dialog.svelte";
  import Field from "./Field.svelte";
  import Problems from "./Problems.svelte";
  import Submit from "./Submit.svelte";

  let { open = $bindable(), name, save }: { open: boolean; name: string; save: (name: string) => Promise<unknown> } = $props();
  const task = new Task();
  let text = $state("");
  let isTried = $state(false);

  // Only when it opens: the name comes again with every look at the panel, over what is being typed.
  $effect(() => {
    if (open) untrack(() => ([text, isTried, task.problems] = [name, false, []]));
  });

  async function submit(e: SubmitEvent) {
    e.preventDefault();
    isTried = true;
    if (!text.trim() || !(await task.run(() => save(text.trim())))) return;
    open = false;
    await fleet.load();
  }
</script>

<Dialog bind:open title={t("rename")}>
  <form class="form" onsubmit={submit} novalidate>
    <Field label={t("name")} error={isTried && !text.trim() ? t("noName") : ""}>{#snippet children(field)}<input class="input" maxlength="60" data-first {...field} bind:value={text} />{/snippet}</Field>
    <Problems list={task.problems} />
    <Submit {task} text={t("save")} oncancel={() => (open = false)} />
  </form>
</Dialog>
