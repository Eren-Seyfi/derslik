<script lang="ts">
  import { onMount } from "svelte";
  import { Broadcast } from "../../bindings/derslik/internal/teacher";
  import { Classroom } from "./classroom.svelte";
  import Enlarged from "./Enlarged.svelte";
  import Lab from "./Lab.svelte";
  import Login from "./Login.svelte";
  import OnAir from "./OnAir.svelte";

  const room = new Classroom();
  const enlarged = $derived(room.state?.devices.find((d) => d.id === room.state?.enlarged));
  onMount(() => room.connect());
</script>

{#if room.state?.phase === "open"}
  <div class="open">
    {#if room.state.broadcast !== Broadcast.BroadcastOff}
      <OnAir {room} devices={room.state.devices} broadcast={room.state.broadcast} />
    {/if}
    <main>
      {#if enlarged}
        {#key enlarged.id}
          <Enlarged {room} device={enlarged} control={room.state.control} />
        {/key}
      {:else}
        <Lab {room} devices={room.state.devices} lesson={room.state.lesson} lock={room.state.lock} files={room.state.files}
          broadcasting={room.state.broadcast !== Broadcast.BroadcastOff} />
      {/if}
    </main>
  </div>
{:else if room.state}
  <Login {room} first={room.state.phase === "setup"} />
{:else if room.error}
  <p class="error">{room.error}</p>
{/if}

<style>
  .open { height: 100vh; display: flex; flex-direction: column; }
  main { flex: 1; min-height: 0; }
  p { padding: 2rem; }
</style>
