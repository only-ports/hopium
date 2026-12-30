<!-- A protocol whose keys are for one phone each: which phone, then its code and its file. -->
<script lang="ts">
  import type { Link, PhoneFile, Profile } from "../api.ts";
  import { call } from "../call.ts";
  import { fleet } from "../fleet.svelte.ts";
  import Icon from "../parts/Icon.svelte";
  import Info from "../parts/Info.svelte";
  import Problems from "../parts/Problems.svelte";
  import Qr from "../parts/Qr.svelte";
  import { Task } from "../task.svelte.ts";
  import { t } from "../words.svelte.ts";

  let { profile, link }: { profile: Profile; link: Link } = $props();
  const task = new Task();
  let file = $state.raw<PhoneFile>();
  let phone = $state(0);
  const phones = $derived(Array.from({ length: fleet.protocol(link.protocol)?.phones ?? 0 }, (_, i) => i + 1));

  async function give(number: number) {
    const done = await task.run(() => call("POST /profiles/{id}/phones", { id: profile.id, body: { file: link.file, phone: number } }));
    if (!done) return;
    [file, phone] = [done.value, number];
    await fleet.load();
  }

  function download() {
    const a = document.createElement("a");
    a.href = URL.createObjectURL(new Blob([file!.text], { type: "text/plain" }));
    a.download = file!.name;
    a.click();
    URL.revokeObjectURL(a.href);
  }
</script>

<div class="form">
  <div class="actions">
    {#each phones as n (n)}
      <button class="button secondary" type="button" aria-pressed={phone === n} disabled={task.busy} onclick={() => give(n)}>{t("file.phone", { number: n })}{#if profile.phonesGiven.includes(n)}<span class="tag">{t("file.given")}</span>{/if}</button>
    {/each}
    <Info text={t("file.about")} />
  </div>
  <Problems list={task.problems} />
  {#if file?.qr}
    <div class="link-block">
      <Qr code={file.qr} label={t("access.qr")} />
      <div class="stack">
        <div class="chips"><span class="muted small">{t("access.scan")}</span>{#each fleet.protocol(link.protocol)?.apps ?? [] as a (a)}<span class="chip">{a}</span>{/each}</div>
        <button class="button secondary" type="button" onclick={download}><Icon name="download" />{t("file.download")}</button>
      </div>
    </div>
  {/if}
</div>
