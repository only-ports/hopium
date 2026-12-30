<!-- The end of the first run: an app, the code of the profile, and the panel says by itself that the phone has come. -->
<script lang="ts">
  import type { Link, Store } from "../api.ts";
  import { call, Refusal } from "../call.ts";
  import { fleet } from "../fleet.svelte.ts";
  import CopyLine from "../parts/CopyLine.svelte";
  import Icon from "../parts/Icon.svelte";
  import Page from "../parts/Page.svelte";
  import Problems from "../parts/Problems.svelte";
  import Qr from "../parts/Qr.svelte";
  import Section from "../parts/Section.svelte";
  import Segmented from "../parts/Segmented.svelte";
  import { session } from "../session.svelte.ts";
  import { Task } from "../task.svelte.ts";
  import { t } from "../words.svelte.ts";
  import PhoneFile from "./PhoneFile.svelte";

  let { id }: { id: string } = $props();
  const profile = $derived(fleet.profile(id)!);
  const loading = new Task();
  let all = $state.raw<Link[]>([]);
  let title = $state("");
  let system = $state<Store["system"]>(/iPhone|iPad|Mac/.test(navigator.userAgent) ? "iphone" : "android");
  // svelte-ignore state_referenced_locally
  let isIn = $state(profile.connected);

  // Without an app for the phone there is nothing to begin with.
  void loading.run(() => call("GET /profiles/{id}/links", { id })).then((done) => {
    all = done?.value ?? [];
  });
  const links = $derived(all.filter((l) => l.stores.some((s) => s.system === system)));
  // With one route the names of the protocols are enough.
  const isOneRoute = $derived(new Set(links.map((l) => l.protocol)).size === links.length);
  const nameOf = (l: Link) => (isOneRoute && fleet.protocol(l.protocol)?.title) || l.title;
  const link = $derived(links.find((l) => l.title === title) ?? links[0]);
  const store = $derived(link?.stores.find((s) => s.system === system));

  $effect(() => {
    if (isIn) return;
    const stop = new AbortController();
    const wait = async () => {
      while (!stop.signal.aborted) {
        try {
          if ((await call("GET /profiles/{id}/arrived", { id, signal: stop.signal })).used) {
            isIn = true;
            await fleet.load();
            return;
          }
        } catch (e) {
          if (stop.signal.aborted) return;
          if (!(e instanceof Refusal)) throw e;
          await new Promise((done) => setTimeout(done, 3000));
        }
      }
    };
    void wait();
    return () => stop.abort();
  });
</script>

<Page title={t("phone.title")} back={{ label: profile.name, href: `/access/${id}` }} isNarrow>
  <Problems list={loading.problems} />
  <!-- Always here, so that nothing moves under the hand when the phone comes. -->
  <section class={["notice", isIn && "good"]} role="status">
    <div>
      <h2 class={["block-title", !isIn && "waiting"]}><Icon name={isIn ? "check" : "loader"} size={18} />{t(isIn ? "phone.done" : "phone.waiting")}</h2>
      <p class="muted small">{t(isIn ? "phone.doneAbout" : "phone.waitingAbout")}</p>
    </div>
    {#if isIn}
      <div class="actions">
        <a class="button secondary" href="/access">{t("phone.others")}</a>
        {#if session.now?.proof === "code"}<a class="button secondary" href="/settings#spare">{t("phone.spare")}</a>{/if}
      </div>
    {/if}
  </section>
  {#if link}
    <div class="choices">
      <Segmented label={t("phone.which")} options={[{ value: "android", label: "Android" }, { value: "iphone", label: "iPhone" }]} value={system} onchange={(v) => (system = v)} />
      {#if links.length > 3}
        <select class="input select" aria-label={t("entry.protocol")} bind:value={() => link.title, (v) => (title = v)}>{#each links as l (l.title)}<option value={l.title}>{nameOf(l)}</option>{/each}</select>
      {:else if links.length > 1}<Segmented label={t("entry.protocol")} options={links.map((l) => ({ value: l.title, label: nameOf(l) }))} value={link.title} onchange={(v) => (title = v)} />{/if}
    </div>
    {#if store && !store.url}
      <Section title={t("phone.install", { app: store.app })} icon="download"><p>{t("phone.byFile", { app: store.app })}</p></Section>
    {:else if store?.qr}
      <Section title={t("phone.install", { app: store.app })} icon="download">
        <div class="link-block">
          <Qr code={store.qr} label={t("phone.installQr", { app: store.app })} isSmall />
          <div class="stack">
            <p>{t("phone.camera")}</p>
            <a class="link" href={store.url} target="_blank" rel="noreferrer">{store.url}<Icon name="external" /></a>
            {#if store.app === "v2rayNG"}<p class="muted small">{t("phone.apk")}</p>{/if}
          </div>
        </div>
      </Section>
    {/if}
    <Section title={t("phone.add")} icon="qr">
      {#if link.qr}
        <div class="link-block">
          <Qr code={link.qr} label={t("access.qr")} />
          <div class="stack">
            <p>{t("phone.scan", { app: store?.app ?? "" })}</p>
            <p class="muted small">{t("phone.byHand")}</p>
            <CopyLine value={link.text} label={link.title} />
          </div>
        </div>
      {:else}{#key link.title}<PhoneFile {profile} {link} />{/key}{/if}
      {#if system === "android" && fleet.protocol(link.protocol)?.tellsList}<p class="muted small after">{t(!link.file && all.some((l) => l.file) ? "phone.wholeBut" : "phone.whole")}</p>{/if}
    </Section>
    {#if !isIn}
      <Section title={t("phone.turnOn")} icon="power">
        <div class="stack">
          <p>{t("phone.stuck")}</p>
          <ul class="hints"><li>{t("phone.stuckOn")}</li><li>{t("phone.stuckPorts")}</li><li>{t("phone.stuckNetwork")}</li><li>{t("phone.stuckOther")}</li></ul>
        </div>
      </Section>
    {/if}
  {/if}
</Page>
