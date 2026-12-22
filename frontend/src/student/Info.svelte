<script lang="ts">
  import { onMount } from "svelte";
  import { Events } from "@wailsio/runtime";
  import { InfoPage, InfoState } from "../../bindings/derslik/internal/shell";

  let info = $state.raw(new InfoState());
  let asked = $state(false);

  onMount(() => {
    // Listen first, then ask, so that no change falls in between.
    const off = Events.On("info:state", (e: { data: InfoState }) => {
      info = e.data;
      if (info.state !== "failed" && info.state !== "teacher-newer") asked = false;
    });
    void InfoPage.State().then((s) => (info = s));
    return off;
  });

  const line = $derived.by(() => {
    switch (info.state) {
      case "current": return "Güncel";
      case "teacher-newer": return "Öğretmen daha yeni sürümde";
      case "receiving": return `Güncelleme alınıyor %${info.percent}`;
      case "installing": return "Güncelleme kuruluyor, program birkaç saniye kapanacak";
      case "failed": return `Son güncelleme başarısız: ${info.error}`;
      case "portable": return "Bu taşınabilir sürüm kendini güncellemez. Öğretmenden yeni Sinif-Ogrenci dosyasını alın.";
    }
    return info.teacher ? "Öğretmene bağlı değil" : "Bu bilgisayar eşleştirilmemiş";
  });

  async function request() {
    asked = true;
    await InfoPage.RequestUpdate();
  }
</script>

<main class={info.state}>
  {#if info.state === "installing"}
    <h1>Program güncelleniyor, birkaç saniye kapanacak</h1>
  {:else}
    <h1>Sürüm {info.version}</h1>
  {/if}
  {#if info.teacher}
    <p class="soft">Öğretmen: {info.teacher}{#if info.teacherVersion} ({info.teacherVersion}){/if}</p>
  {/if}
  <p class="line" role="status">{line}</p>
  {#if info.state === "receiving"}
    <div class="bar" role="progressbar" aria-valuenow={info.percent} aria-valuemin={0} aria-valuemax={100} aria-label="Alınan">
      <span style:width="{info.percent}%"></span>
    </div>
  {/if}
  <div class="actions">
    {#if info.canRequest}
      <button class="primary" onclick={request} disabled={asked}>Öğretmenden güncelleme iste</button>
    {/if}
    <button onclick={() => InfoPage.Close()}>Kapat</button>
  </div>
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
  main.installing { border-left-color: var(--chalk); }
  h1 { font-size: 1rem; font-variant-numeric: tabular-nums; }
  p { margin: 0; }
  .soft { font-size: 0.85rem; color: var(--ink-soft); overflow: hidden; text-overflow: ellipsis; white-space: nowrap; }
  .line { font-size: 0.9rem; }
  .failed .line { color: var(--alarm); }
  .bar { height: 8px; border-radius: 4px; background: var(--line); overflow: hidden; }
  .bar span { display: block; height: 100%; background: var(--board); transition: width 0.25s; }
  .actions { margin-top: auto; display: flex; justify-content: flex-end; gap: 0.5rem; }
  .actions button { padding: 0.3rem 0.8rem; }
  @media (prefers-reduced-motion: reduce) { .bar span { transition: none; } }
</style>
