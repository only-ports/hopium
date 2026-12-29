<!-- The one address of a profile that renews itself. -->
<script lang="ts">
  import type { Profile, QR } from "../api.ts";
  import { call } from "../call.ts";
  import CopyLine from "../parts/CopyLine.svelte";
  import Qr from "../parts/Qr.svelte";
  import Section from "../parts/Section.svelte";
  import { Task } from "../task.svelte.ts";
  import { t } from "../words.svelte.ts";

  let { profile }: { profile: Profile } = $props();
  const loading = new Task();
  let code = $state.raw<QR>();
  $effect(() => {
    void profile.page;
    void loading.run(() => call("GET /profiles/{id}/page", { id: profile.id })).then((done) => (code = done?.value));
  });
</script>

<Section title={t("page.title")}>
  <div class="link-block">
    {#if code}<Qr {code} label={t("access.qr")} />{/if}
    <div class="stack"><CopyLine value={profile.page} label={t("page.title")} isMain /><p class="muted small">{t("page.about", { name: profile.name })}</p></div>
  </div>
</Section>
