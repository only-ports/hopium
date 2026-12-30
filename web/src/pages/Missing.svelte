<script lang="ts">
  import Page from "../parts/Page.svelte";
  import { t } from "../words.svelte.ts";
</script>

<Page title={t("missing.title")} isNarrow>
  <section class="notice"><p>{t("missing.text")}</p><a class="button secondary" href="/">{t("overview.title")}</a></section>
</Page>
