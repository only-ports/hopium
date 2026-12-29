<!-- The last step of the first run. The profile of the owner is made on the way, there is nothing to ask about it. -->
<script lang="ts">
  import { call } from "../call.ts";
  import { fleet } from "../fleet.svelte.ts";
  import Icon from "../parts/Icon.svelte";
  import Problems from "../parts/Problems.svelte";
  import { router } from "../router.svelte.ts";
  import { Task } from "../task.svelte.ts";
  import { t } from "../words.svelte.ts";

  const task = new Task();

  async function connect() {
    let id = fleet.profiles[0]?.id;
    if (!id) {
      const done = await task.run(() => call("POST /profiles", { body: { name: t("names.me"), group: fleet.state!.groups[0].id, until: "", traffic: "" } }));
      if (!done) return;
      id = done.value.id;
      await fleet.load();
    }
    router.go(`/phone/${id}`);
  }
</script>

<section class="notice">
  <div><h2 class="block-title">{t("server.ready")}</h2><p class="muted small">{t("server.readyAbout")}</p></div>
  <button class="button primary" type="button" disabled={task.busy} aria-busy={task.busy} onclick={connect}>{#if task.busy}<Icon name="loader" />{/if}{t("phone.title")}</button>
</section>
<Problems list={task.problems} />
