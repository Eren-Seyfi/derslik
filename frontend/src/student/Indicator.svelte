<script lang="ts">
  import { onMount, tick } from "svelte";
  import { Events } from "@wailsio/runtime";
  import { IndicatorPage } from "../../bindings/derslik/internal/shell";
  import { Mode } from "../../bindings/derslik/internal/student";

  let mode = $state<Mode>(Mode.ModeWatch);

  // Capture and control wait for Shown: the text is in the page by then.
  async function show(next: Mode) {
    mode = next;
    await tick();
    await IndicatorPage.Shown(next);
  }

  onMount(() => {
    // Listen first, then ask, so that no change falls in between.
    const off = Events.On("indicator:mode", (e: { data: Mode }) => void show(e.data));
    void IndicatorPage.Mode().then(show);
    return off;
  });
</script>

<div role="status" class={mode}>
  {#if mode === Mode.ModeControl}
    <svg viewBox="0 0 24 24" aria-hidden="true"><path d="m5 3 14 8-6 1.6L9.6 19 5 3Z" /></svg>
    Öğretmen bilgisayarınızı kontrol ediyor
  {:else}
    <svg viewBox="0 0 24 24" aria-hidden="true">
      <path d="M2 12s3.6-6.5 10-6.5S22 12 22 12s-3.6 6.5-10 6.5S2 12 2 12Z" />
      <circle cx="12" cy="12" r="3" />
    </svg>
    Ekranınız öğretmen tarafından izleniyor
  {/if}
</div>

<style>
  div {
    display: flex;
    align-items: center;
    justify-content: center;
    gap: 0.6rem;
    height: 100vh;
    background: var(--chalk);
    color: var(--ink);
    font-weight: 650;
    user-select: none;
  }
  .control { background: var(--alarm); color: #fff; }
  svg { width: 1.4rem; fill: none; stroke: currentColor; stroke-width: 2; stroke-linejoin: round; }
</style>
