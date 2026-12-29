<script lang="ts">
  import AppCode from "./door/AppCode.svelte";
  import Away from "./door/Away.svelte";
  import Login from "./door/Login.svelte";
  import Refused from "./door/Refused.svelte";
  import Start from "./door/Start.svelte";
  import Shell from "./pages/Shell.svelte";
  import { session } from "./session.svelte.ts";

  void session.load();
</script>

{#if session.trouble === "address"}<Refused />
{:else if !session.now}
  {#if session.trouble}<Away />{/if}
{:else if session.now.stage === "new"}<Start />
{:else if session.now.stage === "app"}<AppCode />
{:else if session.now.stage === "login"}<Login />
{:else}<Shell />{/if}
