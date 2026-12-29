<!-- One question before something goes away. -->
<script lang="ts">
  import type { Snippet } from "svelte";
  import type { Task } from "../task.svelte.ts";
  import { t } from "../words.svelte.ts";
  import Dialog from "./Dialog.svelte";
  import Problems from "./Problems.svelte";
  import Submit from "./Submit.svelte";

  type Props = { open: boolean; title: string; text: string; task: Task; run: () => Promise<unknown>; button?: string; children?: Snippet };
  let { open = $bindable(), title, text, task, run, button = t("delete"), children }: Props = $props();

  async function submit(e: SubmitEvent) {
    e.preventDefault();
    if (await task.run(run)) open = false;
  }
</script>

<Dialog bind:open {title}>
  <form class="form" onsubmit={submit}>
    <p>{text}</p>
    {@render children?.()}
    <Problems list={task.problems} />
    <Submit {task} text={button} isDanger oncancel={() => (open = false)} />
  </form>
</Dialog>
