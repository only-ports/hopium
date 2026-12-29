<!-- The buttons of a form. While the panel works, the main one says so and can not be pressed twice. -->
<script lang="ts">
  import type { Task } from "../task.svelte.ts";
  import { t } from "../words.svelte.ts";
  import Icon from "./Icon.svelte";

  type Props = { task: Task; text: string; isDanger?: boolean; oncancel?: () => void };
  let { task, text, isDanger = false, oncancel }: Props = $props();
</script>

<div class="actions end">
  {#if oncancel}<button class="button secondary" type="button" onclick={oncancel}>{t("cancel")}</button>{/if}
  <button class={["button", isDanger ? "danger" : "primary"]} type="submit" disabled={task.busy || !!task.pause} aria-busy={task.busy}>{#if task.busy}<Icon name="loader" />{/if}{text}</button>
</div>
