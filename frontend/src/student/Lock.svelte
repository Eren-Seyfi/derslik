<script lang="ts">
  import { onMount, tick } from "svelte";
  import { Events } from "@wailsio/runtime";
  import { LockPage } from "../../bindings/derslik/internal/shell";

  let mode = $state("");

  // Input is held only after Shown: the notice is in the page by then.
  async function show(next: string) {
    mode = next;
    await tick();
    await LockPage.Shown(next);
  }

  onMount(() => {
    // Listen first, then ask, so that no change falls in between.
    const off = Events.On("lock:mode", (e: { data: string }) => void show(e.data));
    void LockPage.Mode().then(show);
    return off;
  });
</script>

{#if mode === "screen"}
  <main role="status">
    <svg viewBox="0 0 24 24" aria-hidden="true"><rect x="5" y="10.5" width="14" height="10" rx="2" /><path d="M8 10.5V7a4 4 0 0 1 8 0v3.5" /></svg>
    <h1>Lütfen öğretmeni dinleyin</h1>
    <p>Ekranınız, klavyeniz ve fareniz öğretmen tarafından kilitlendi.</p>
  </main>
{:else if mode === "input"}
  <div role="status">
    <svg viewBox="0 0 24 24" aria-hidden="true"><rect x="5" y="10.5" width="14" height="10" rx="2" /><path d="M8 10.5V7a4 4 0 0 1 8 0v3.5" /></svg>
    Klavye ve fare öğretmen tarafından kilitlendi
  </div>
{/if}

<style>
  main {
    height: 100vh;
    display: grid;
    place-content: center;
    justify-items: center;
    gap: 0.75rem;
    background: var(--board-deep);
    color: #fff;
    text-align: center;
    user-select: none;
    cursor: default;
  }
  main svg { width: 5rem; color: var(--chalk); }
  h1 { margin: 0; font-size: 2.6rem; font-weight: 700; }
  main p { margin: 0; font-size: 1.25rem; opacity: 0.85; }
  div {
    display: flex;
    align-items: center;
    justify-content: center;
    gap: 0.6rem;
    height: 48px;
    background: var(--board-deep);
    color: #fff;
    font-weight: 650;
    user-select: none;
  }
  div svg { width: 1.4rem; color: var(--chalk); }
  svg { fill: none; stroke: currentColor; stroke-width: 1.8; stroke-linejoin: round; stroke-linecap: round; }
</style>
