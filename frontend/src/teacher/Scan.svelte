<script lang="ts">
  import { onMount } from "svelte";
  import { AskState } from "../../bindings/derslik/internal/teacher";
  import Dialog from "../shared/Dialog.svelte";
  import { Adding, pending, progress } from "./adding.svelte";

  let { fingerprint, onclose }: { fingerprint: string; onclose: () => void } = $props();

  const adding = new Adding();
  // Student computers call every second, so a few seconds show them all.
  const scanTime = 3000;
  let scanning = $state(true);
  let scanEnd: ReturnType<typeof setTimeout>;

  const fresh = $derived(adding.devices.filter((d) => !d.known).length);

  function scan() {
    scanning = true;
    clearTimeout(scanEnd);
    scanEnd = setTimeout(() => (scanning = false), scanTime);
  }

  onMount(() => {
    const close = adding.open();
    scan();
    return () => {
      clearTimeout(scanEnd);
      close();
    };
  });
</script>

<Dialog title="Ağdaki bilgisayarlar" {onclose}>
  <p class="soft" role="status">
    {#if scanning}Ağ taranıyor…
    {:else if adding.devices.length > 0}{adding.devices.length} bilgisayar bulundu, {fresh} tanesi listenizde yok.
    {:else}Bilgisayar bulunamadı. Öğrenci bilgisayarları açık ve bu bilgisayarla aynı ağda olmalı, öğrenci programı kurulu olmalı.{/if}
  </p>

  {#if adding.devices.length > 0}
    <ul>
      {#each adding.devices as d (d.id)}
        <li class={{ asked: pending(d.state) }}>
          <div>
            <strong>{d.hostname}</strong> <span class="soft">{d.address}</span>
            {#if d.state}
              <p role="status" class={{ error: d.state === AskState.AskRejected || d.state === AskState.AskFailed }}>{progress(d.state)}</p>
            {:else if d.outdated}
              <p class="error">Program sürümü farklı. Bu bilgisayarı güncelleyin.</p>
            {:else if d.known}
              <p class="soft">{d.online ? "Listenizde, bağlı." : "Listenizde, bağlı değil."}</p>
            {/if}
          </div>
          {#if !d.online && !d.outdated && d.state !== AskState.AskAdded}
            <button onclick={() => adding.connect(d.id)} disabled={pending(d.state)}>
              <svg viewBox="0 0 24 24" aria-hidden="true"><path d="M9 15l6-6M10.5 6.5l1.6-1.6a4.6 4.6 0 0 1 6.5 6.5L17 13M13.5 17.5l-1.6 1.6a4.6 4.6 0 0 1-6.5-6.5L7 11" /></svg>
              Bağlan
            </button>
          {/if}
        </li>
      {/each}
    </ul>
  {/if}

  <p class="error" role="alert">{adding.error}</p>
  <p class="soft">Bu pencere açık kaldıkça istekler geçerlidir. Bu bilgisayarın parmak izi: <span class="print">{fingerprint}</span></p>
  <div class="end">
    <button onclick={scan} disabled={scanning}>Yeniden tara</button>
    <button class="primary" onclick={onclose}>Bitti</button>
  </div>
</Dialog>

<style>
  ul { margin: 0.75rem 0; padding: 0; list-style: none; display: grid; gap: 0.4rem; max-height: 50vh; overflow: auto; }
  li { display: flex; align-items: center; gap: 0.75rem; padding: 0.5rem 0.75rem; border: 1px solid var(--line); border-radius: 6px; background: #fff; }
  li.asked { border-color: var(--board); }
  li div { flex: 1; min-width: 0; overflow-wrap: anywhere; }
  li button { display: flex; align-items: center; gap: 0.4rem; white-space: nowrap; }
  svg { width: 1.2rem; fill: none; stroke: currentColor; stroke-width: 2; stroke-linecap: round; stroke-linejoin: round; }
  .print { white-space: nowrap; font-variant-numeric: tabular-nums; user-select: text; }
  .end { display: flex; justify-content: flex-end; gap: 0.5rem; margin-top: 1rem; }
</style>
