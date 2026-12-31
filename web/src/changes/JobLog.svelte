<!-- What a job on a server is doing: every step as it goes, how long it took, and what usually comes next. -->
<script lang="ts">
  import type { Job, JobStep } from "../api.ts";
  import Icon from "../parts/Icon.svelte";
  import { amount } from "../units.ts";
  import { t, words, type Key } from "../words.svelte.ts";

  let { job }: { job: Job } = $props();
  const usual = ["connect", "state", "programs", "upload", "check", "files", "restart", "ports", "people", "look"];
  const isRunning = $derived(job.state === "running");
  /** Steps are only guessed for a setup: a removal is over at once. */
  const later = $derived.by(() => {
    if (!isRunning || job.kind !== "apply") return [];
    const at = Math.max(-1, ...job.steps.map((s) => usual.indexOf(s.code)));
    return usual.slice(at + 1);
  });

  const titleOf = (code: string, values: Record<string, string> = {}) => t(`job.steps.${code}` as Key, values);
  function noteOf({ code, values, ended }: JobStep): string {
    if (code === "upload") return ended ? amount(Number(values.size)) : t("job.sent", { sent: amount(Number(values.sent)), size: amount(Number(values.size)) });
    return values.address ?? values.sites ?? (values.xray ? `Xray ${values.xray}` : (values.detail ?? ""));
  }
  const tookOf = ({ started, ended }: JobStep) => (ended - started >= 100 ? t("job.took", { n: words.number((ended - started) / 1000, 1) }) : "");
</script>

<ol class="progress" role="status">
  {#each job.steps as s, i (i)}
    <li class={s.isTrouble ? "failed" : s.ended ? "done" : "now"}>
      <span class="step-mark"><Icon name={s.isTrouble ? "close" : s.ended ? "check" : "loader"} size={14} /></span>
      <span class="progress-text">{titleOf(s.code, s.values)}{#if noteOf(s)}<span class="muted small mono">{noteOf(s)}</span>{/if}</span>
      {#if s.ended}<span class="muted small mono">{tookOf(s)}</span>{/if}
    </li>
  {/each}
  {#each later as code (code)}
    <li class="later"><span class="step-mark"></span><span class="progress-text">{titleOf(code)}</span></li>
  {/each}
</ol>
