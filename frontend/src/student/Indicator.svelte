<script lang="ts">
  import { onMount } from "svelte";
  import { IndicatorPage } from "../../bindings/derslik/internal/shell";

  // Capture starts only after this call: the text below is in the page by now.
  onMount(() => {
    void IndicatorPage.Ready();
  });
</script>

<div role="status">
  <svg viewBox="0 0 24 24" aria-hidden="true">
    <path d="M2 12s3.6-6.5 10-6.5S22 12 22 12s-3.6 6.5-10 6.5S2 12 2 12Z" />
    <circle cx="12" cy="12" r="3" />
  </svg>
  Ekranınız öğretmen tarafından izleniyor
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
  svg { width: 1.4rem; fill: none; stroke: currentColor; stroke-width: 2; }
</style>
