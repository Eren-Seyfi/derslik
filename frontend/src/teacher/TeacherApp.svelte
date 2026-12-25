<script lang="ts">
  import { onMount } from "svelte";
  import { Broadcast, OnlinePhase } from "../../bindings/derslik/internal/teacher";
  import { Classroom } from "./classroom.svelte";
  import Enlarged from "./Enlarged.svelte";
  import Board from "./Board.svelte";
  import Lab from "./Lab.svelte";
  import Login from "./Login.svelte";
  import OnAir from "./OnAir.svelte";
  import UpdatePrompt from "./UpdatePrompt.svelte";
  import { showPrompt } from "./info";

  const room = new Classroom();
  const enlarged = $derived(room.state?.devices.find((d) => d.id === room.state?.enlarged));
  const online = $derived(room.state?.devices.filter((d) => d.status !== "offline" && d.status !== "update").length ?? 0);
  let boardOpen = $state(false);
  // "Sonra" hides the new-version window until the program opens again.
  let dismissed = $state("");
  onMount(() => room.connect());
</script>

{#if room.online?.phase === OnlinePhase.OnlineInstalling}
  <p class="updating" role="status">Güncelleniyor, program yeniden açılacak.</p>
{/if}
{#if room.online && showPrompt(room.online, dismissed)}
  <UpdatePrompt {room} view={room.online} onclose={() => (dismissed = room.online?.latest ?? "")} />
{/if}

{#if room.state?.phase === "open"}
  <div class="open">
    {#if room.state.broadcast !== Broadcast.BroadcastOff}
      <OnAir {room} devices={room.state.devices} broadcast={room.state.broadcast} {boardOpen} onboard={() => (boardOpen = true)} />
    {/if}
    <main>
      {#if enlarged}
        {#key enlarged.id}
          <Enlarged {room} device={enlarged} control={room.state.control} presenting={room.state.presenting}
            presentPending={room.state.presentPending} presentFailed={room.state.presentFailed} />
        {/key}
      {:else if boardOpen}
        <Board sharing={room.state.broadcast === Broadcast.BroadcastBoard} {online} onclose={() => (boardOpen = false)} />
      {:else}
        <Lab {room} onboard={() => (boardOpen = true)} devices={room.state.devices} lesson={room.state.lesson} lock={room.state.lock} files={room.state.files}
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
  .updating { margin: 0; padding: 0.6rem 1.5rem; background: #f6ecc8; font-weight: 600; }
</style>
