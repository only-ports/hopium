<!-- Three steps: where the server is, whether it is the right one, how to get into it. Then it is set up at once: there is nobody on it to disconnect. -->
<script lang="ts">
  import type { NewServer, Offer, Problem } from "../api.ts";
  import { call, Refusal } from "../call.ts";
  import { fleet } from "../fleet.svelte.ts";
  import Callout from "../parts/Callout.svelte";
  import CopyLine from "../parts/CopyLine.svelte";
  import Field from "../parts/Field.svelte";
  import Icon from "../parts/Icon.svelte";
  import Page from "../parts/Page.svelte";
  import Problems from "../parts/Problems.svelte";
  import Submit from "../parts/Submit.svelte";
  import { router } from "../router.svelte.ts";
  import { Task } from "../task.svelte.ts";
  import { t } from "../words.svelte.ts";
  import PickEntries, { type Choice } from "./PickEntries.svelte";
  import Step from "./Step.svelte";

  /** Ticked for a new server: they look different to a network, so when one is blocked the other may stay. */
  const usual = ["vless-xhttp", "amneziawg"];
  /** Its app is not out yet. It can be added later. */
  const hidden = ["placebo"];
  const print = "ssh-keygen -lf /etc/ssh/ssh_host_ed25519_key.pub";

  const isFirst = !fleet.servers.length;
  const saving = new Task();
  let step = $state(1);
  let name = $state("");
  let address = $state("");
  let port = $state("22");
  let isTried = $state(false);
  let key = $state("");
  let isWrong = $state(false);
  let offer = $state.raw<Offer>();
  let choices = $state<Choice[]>([]);
  let picks = $state<PickEntries>();
  let isPickTried = $state(false);
  let form = $state<HTMLFormElement>();

  /** What the panel is trying again and again: to see the server, then to get into it. */
  let trying = $state<"meet" | "enter">();
  let trouble = $state.raw<Problem[]>([]);

  const errors = $derived({
    name: name.trim() ? "" : t("new.noName"),
    address: /^[\w.:-]+$/.test(address.trim()) ? "" : t("new.noAddress"),
    port: Number(port) >= 1 && Number(port) <= 65535 ? "" : t("entry.badPort"),
  });
  const isValid = $derived(!Object.values(errors).some(Boolean));
  const shown = $derived(isTried ? errors : { name: "", address: "", port: "" });

  const about = $derived.by((): NewServer => {
    const host = address.trim();
    return { name: name.trim(), address: host, ssh: `root@${host.includes(":") ? `[${host}]` : host}:${port}`, key, entries: [], route: isFirst ? t("names.route") : "", group: isFirst ? t("names.group") : "" };
  });

  function begin() {
    isTried = true;
    if (isValid) trying = "meet";
    else requestAnimationFrame(() => form?.querySelector<HTMLElement>("[aria-invalid=true]")?.focus());
  }

  // The panel does not know when the command has been run, so it asks until the server lets it in.
  $effect(() => {
    if (!trying) return;
    const now = trying;
    const body = about;
    const stop = new AbortController();
    const again = async () => {
      while (!stop.signal.aborted) {
        try {
          if (now === "meet") met((await call("POST /servers/meet", { body, signal: stop.signal })).key);
          else entered(await call("POST /servers/inspect", { body, signal: stop.signal }));
          return;
        } catch (e) {
          if (stop.signal.aborted) return;
          if (!(e instanceof Refusal)) throw e;
          trouble = e.problems;
          // Waiting helps only while the server is silent or the command has not been run.
          if (!["ssh-unreachable", "ssh-refused", "ssh-lost", "panel-away"].includes(e.problems[0].code)) {
            trying = undefined;
            return;
          }
        }
        await new Promise((done) => setTimeout(done, 3000));
      }
    };
    void again();
    return () => stop.abort();
  });

  function met(found: string) {
    [key, trying, trouble, isWrong, step] = [found, undefined, [], false, 2];
  }

  function entered(found: Offer) {
    [offer, trying, trouble, step] = [found, undefined, [], 3];
    const taken: Record<string, number[]> = { tcp: [], udp: [] };
    const known = fleet.state?.protocols ?? [];
    const order = [...usual, ...known.map((p) => p.id).filter((id) => !usual.includes(id) && !hidden.includes(id))];
    choices = order.flatMap((id) => {
      const protocol = known.find((p) => p.id === id);
      if (!protocol) return [];
      const free = found.ports[id] ?? [];
      const best = free.find((p) => !taken[protocol.network].includes(p)) ?? free[0];
      taken[protocol.network].push(best);
      return [{ protocol: id, title: protocol.title, network: protocol.network, isOn: usual.includes(id), port: String(best ?? ""), site: protocol.fields.site ? found.site : undefined }];
    });
  }

  function back(to: number) {
    [step, trying, trouble, isWrong] = [to, undefined, [], false];
    if (to === 1) key = "";
  }

  async function add(e: SubmitEvent) {
    e.preventDefault();
    isPickTried = true;
    const chosen = choices.filter((c) => c.isOn);
    if (!chosen.length || chosen.some((c) => picks?.errorOf(c) || c.site?.trim() === "")) return;
    const entries = chosen.map((c) => ({ protocol: c.protocol, port: Number(c.port), fields: (c.site ? { site: c.site.trim() } : {}) as Record<string, string> }));
    const done = await saving.run(async () => {
      const { id } = await call("POST /servers", { body: { ...about, entries } });
      await call("POST /servers/{id}/apply", { id, body: { plan: "" } });
      return id;
    });
    await fleet.load();
    if (done) router.replace(`/servers/${done.value}`);
  }
</script>

{#snippet waiting(text: string)}
  <p class="waiting" role="status"><Icon name="loader" />{text}</p>
{/snippet}

<Page title={t("servers.add")} back={{ label: t("servers.title"), href: "/servers" }} isNarrow>
  <ol class="steps">
    <Step number={1} now={step} title={t("new.where")} summary="{name}, {address}" onedit={() => back(1)}>
      <form
        class="form"
        bind:this={form}
        novalidate
        onsubmit={(e) => {
          e.preventDefault();
          begin();
        }}
      >
        <Field label={t("server.name")} hint={t("new.nameHint")} error={shown.name}>
          {#snippet children(field)}<input class="input" autocomplete="off" maxlength="60" {...field} bind:value={name} />{/snippet}
        </Field>
        <div class="pair">
          <Field label={t("server.address")} hint={t("new.addressHint")} error={shown.address}>
            {#snippet children(field)}<input class="input" autocapitalize="off" autocomplete="off" spellcheck="false" {...field} bind:value={address} />{/snippet}
          </Field>
          <Field label={t("server.sshPort")} error={shown.port}>
            {#snippet children(field)}<input class="input port" inputmode="numeric" maxlength="5" {...field} bind:value={port} />{/snippet}
          </Field>
        </div>
        <div class="stack">
          <p>{t("new.run")}</p>
          <CopyLine value={fleet.state?.allow ?? ""} label={t("command")} isTall isMain={!trying} oncopy={begin} />
          <p class="muted small">{t("new.runAbout")}</p>
        </div>
        <Problems list={trouble} level="warning" />
        {#if trying}{@render waiting(t("new.waiting", { address }))}{:else}<div class="actions"><button class="button secondary" type="submit">{t("new.haveRun")}</button></div>{/if}
      </form>
    </Step>

    <Step number={2} now={step} title={t("new.compare")} summary={t("new.same")}>
      <div class="stack">
        <p>{t("new.shows", { address })}</p>
        <p class="print" dir="ltr">{key}</p>
      </div>
      {#if isWrong}
        <Callout level="danger">{t("new.stop")}</Callout>
        <div class="actions">
          <button class="button secondary" type="button" onclick={() => back(1)}>{t("new.changeAddress")}</button>
          <button class="button secondary" type="button" onclick={() => (isWrong = false)}>{t("new.compareAgain")}</button>
        </div>
      {:else}
        <div class="stack">
          <p>{t("new.compareWith")}</p>
          <CopyLine value={print} label={t("command")} />
          <p class="muted small">{t("new.compareAbout")}</p>
        </div>
        <Problems list={trouble} level="warning" />
        {#if trying}{@render waiting(t("new.entering"))}
        {:else}
          <div class="actions">
            <button class="button primary" type="button" onclick={() => (trying = "enter")}>{t("new.same")}</button>
            <button class="button secondary" type="button" onclick={() => (isWrong = true)}>{t("new.different")}</button>
          </div>
        {/if}
      {/if}
    </Step>

    <Step number={3} now={step} title={t("new.entries")}>
      <form class="form" onsubmit={add} novalidate>
        <p>{t("new.entriesAbout")}</p>
        {#if offer && !offer.tested}<Callout level="warning">{t("new.untested", { os: offer.os })}</Callout>{/if}
        <PickEntries bind:this={picks} bind:list={choices} isTried={isPickTried} />
        <Problems list={saving.problems} />
        <Submit task={saving} text={t("new.install")} />
      </form>
    </Step>
  </ol>
</Page>
