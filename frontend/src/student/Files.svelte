<script lang="ts">
  import { onMount } from "svelte";
  import { Events } from "@wailsio/runtime";
  import { FilesPage, FilesState } from "../../bindings/derslik/internal/shell";

  let info = $state.raw(new FilesState());
  let error = $state("");

  const reasons: Record<string, string> = {
    no_space: "Diskte yeterli yer yok.",
    write_failed: "Dosyalar kaydedilemedi.",
    cancelled: "Öğretmen gönderimi durdurdu.",
    disconnected: "Öğretmenle bağlantı koptu.",
  };

  const percent = $derived(info.total > 0 ? Math.min(100, Math.floor((info.done * 100) / info.total)) : 0);

  onMount(() => {
    // Listen first, then ask, so that no change falls in between.
    const off = Events.On("files:state", (e: { data: FilesState }) => {
      info = e.data;
      error = "";
    });
    void FilesPage.State().then((s) => (info = s));
    return off;
  });

  async function open() {
    try {
      await FilesPage.Open();
    } catch {
      error = "Klasör açılamadı.";
    }
  }
</script>

<main class={info.phase}>
  {#if info.phase === "receiving"}
    <h1>Öğretmenden dosya geliyor</h1>
    <p class="name">{info.name}</p>
    <div class="bar" role="progressbar" aria-valuenow={percent} aria-valuemin={0} aria-valuemax={100} aria-label="Alınan">
      <span style:width="{percent}%"></span>
    </div>
  {:else if info.phase === "received"}
    <h1>Öğretmen dosya gönderdi</h1>
    <p class="name">{info.name}</p>
    <p class="soft">{error || "Belgeler › Sınıf klasörüne kaydedildi."}</p>
    <div class="actions">
      <button onclick={() => FilesPage.Close()}>Kapat</button>
      <button class="primary" onclick={open}>Klasörü aç</button>
    </div>
  {:else if info.phase === "failed"}
    <h1>Dosya alınamadı</h1>
    <p class="name">{info.name}</p>
    <p class="soft">{reasons[info.reason] ?? reasons.write_failed}</p>
    <div class="actions">
      <button onclick={() => FilesPage.Close()}>Kapat</button>
    </div>
  {/if}
</main>

<style>
  main {
    height: 100vh;
    display: flex;
    flex-direction: column;
    gap: 0.3rem;
    padding: 0.85rem 1rem;
    border-left: 5px solid var(--board);
    background: #fff;
    user-select: none;
    cursor: default;
  }
  main.failed { border-left-color: var(--alarm); }
  h1 { font-size: 1rem; }
  .name { overflow: hidden; text-overflow: ellipsis; white-space: nowrap; font-weight: 600; }
  .soft { font-size: 0.85rem; }
  .bar { margin-top: auto; height: 8px; border-radius: 4px; background: var(--line); overflow: hidden; }
  .bar span { display: block; height: 100%; background: var(--board); transition: width 0.25s; }
  .actions { margin-top: auto; display: flex; justify-content: flex-end; gap: 0.5rem; }
  .actions button { padding: 0.3rem 0.8rem; }
  @media (prefers-reduced-motion: reduce) { .bar span { transition: none; } }
</style>
