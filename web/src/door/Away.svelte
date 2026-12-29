<!-- The panel does not answer at all. -->
<script lang="ts">
  import { session } from "../session.svelte.ts";
  import { t } from "../words.svelte.ts";
  import Door from "./Door.svelte";

  $effect(() => {
    const timer = setInterval(() => session.load(), 3000);
    return () => clearInterval(timer);
  });
</script>

<Door title={t("away.title")} about={t("away.about")}>
  <div class="actions"><button class="button primary" type="button" onclick={() => session.load()}>{t("retry")}</button></div>
</Door>
