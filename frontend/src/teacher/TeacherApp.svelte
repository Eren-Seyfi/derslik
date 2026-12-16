<script lang="ts">
  import { onMount } from "svelte";
  import { Classroom } from "./classroom.svelte";
  import Lab from "./Lab.svelte";
  import Login from "./Login.svelte";

  const room = new Classroom();
  onMount(() => room.connect());
</script>

{#if room.state?.phase === "open"}
  <Lab {room} devices={room.state.devices} lesson={room.state.lesson} />
{:else if room.state}
  <Login {room} first={room.state.phase === "setup"} />
{:else if room.error}
  <p class="error">{room.error}</p>
{/if}

<style>
  p { padding: 2rem; }
</style>
