<script lang="ts">
  import Icon from "../parts/Icon.svelte";
  import { t } from "../words.svelte.ts";
</script>

<div class="empty">
  <h2 class="empty-title">{t("servers.none")}</h2>
  <p class="muted">{t("servers.noneText")}</p>
  <a class="button primary" href="/servers/new"><Icon name="plus" />{t("servers.add")}</a>
</div>
