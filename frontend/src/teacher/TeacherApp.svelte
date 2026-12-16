<script lang="ts">
  import { onMount } from "svelte";
  import { Classroom } from "./classroom.svelte";
  import Enlarged from "./Enlarged.svelte";
  import Lab from "./Lab.svelte";
  import Login from "./Login.svelte";

  const room = new Classroom();
  const enlarged = $derived(room.state?.devices.find((d) => d.id === room.state?.enlarged));
  onMount(() => room.connect());
</script>

{#if room.state?.phase === "open" && enlarged}
  {#key enlarged.id}
    <Enlarged {room} device={enlarged} control={room.state.control} />
  {/key}
{:else if room.state?.phase === "open"}
  <Lab {room} devices={room.state.devices} lesson={room.state.lesson} />
{:else if room.state}
  <Login {room} first={room.state.phase === "setup"} />
{:else if room.error}
  <p class="error">{room.error}</p>
{/if}

<style>
  p { padding: 2rem; }
</style>
