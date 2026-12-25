<script lang="ts">
  import { OnlinePhase, Service, type OnlineView } from "../../bindings/derslik/internal/teacher";
  import Dialog from "../shared/Dialog.svelte";
  import type { Classroom } from "./classroom.svelte";
  import Notes from "./Notes.svelte";

  let { room, view, onclose }: { room: Classroom; view: OnlineView; onclose: () => void } = $props();

  const downloading = $derived(view.phase === OnlinePhase.OnlineDownloading);
  const failed = $derived(view.phase === OnlinePhase.OnlineFailed);
  const title = $derived(
    failed ? "Güncelleme kurulamadı" : downloading ? "Yeni sürüm indiriliyor" : "Yeni sürüm hazır",
  );
  const megabytes = new Intl.NumberFormat("tr-TR", { maximumFractionDigits: 1 });
  const size = $derived(view.size > 0 ? `${megabytes.format(view.size / 1e6)} MB` : "");
</script>

<Dialog {title} {onclose} medium>
  {#snippet header()}
    <header>
      <div class={["mark", { failed }]} aria-hidden="true">
        {#if failed}
          <svg viewBox="0 0 24 24"><path d="M12 6v8M12 18v.5" /></svg>
        {:else}
          <svg viewBox="0 0 24 24"><path d="M12 4v11M7 10.5l5 5 5-5M5 20h14" /></svg>
        {/if}
      </div>
      <div>
        <h2>{title}</h2>
        <p class="versions">
          {#if view.current}<s>{view.current}</s><span class="arrow" aria-label="yerine">→</span>{/if}
          <strong>{view.latest}</strong>
          {#if size}<span class="size">· {size}</span>{/if}
        </p>
      </div>
    </header>
  {/snippet}

  {#if downloading}
    <div class="progress" role="status">
      <progress max="100" value={view.percent}></progress>
      <span>%{view.percent}</span>
    </div>
  {:else if failed}
    <p class="error" role="alert">{view.error}</p>
  {/if}

  <Notes text={view.notesVersion === view.latest ? view.notes : ""} tall />

  <p class="soft">Program kapanıp yeni sürümle açılır. Öğrenciler bağlandıklarında kendiliğinden güncellenir.</p>
  <div class="actions">
    <!-- Enter must not install by mistake: the dialog starts on Kapat. -->
    <button onclick={onclose} disabled={downloading} data-start>Kapat</button>
    <button class="primary" onclick={() => room.run(() => Service.InstallOnline())} disabled={downloading}>
      {failed ? "Yeniden dene" : "Yeniden başlat ve kur"}
    </button>
  </div>
</Dialog>

<style>
  header { display: flex; gap: 1rem; align-items: center; margin-bottom: 1rem; }
  h2 { margin: 0; font-size: 1.3rem; }
  .mark {
    flex: none;
    display: grid;
    place-items: center;
    width: 3.5rem;
    height: 3.5rem;
    border-radius: 12px;
    background: var(--board);
  }
  .mark.failed { background: var(--alarm); }
  .mark svg { width: 1.9rem; height: 1.9rem; fill: none; stroke: var(--chalk); stroke-width: 2.2; stroke-linecap: round; stroke-linejoin: round; }
  .mark.failed svg { stroke: #fff; stroke-width: 2.6; }
  .versions { margin: 0.2rem 0 0; color: var(--ink-soft); font-variant-numeric: tabular-nums; }
  .versions s { opacity: 0.75; }
  .versions strong { color: var(--ink); font-weight: 650; }
  .arrow { margin: 0 0.4rem; }
  .size { margin-left: 0.3rem; }
  .progress { display: flex; align-items: center; gap: 0.6rem; margin: 0 0 0.75rem; font-variant-numeric: tabular-nums; }
  progress { flex: 1; accent-color: var(--board); }
  .error { margin: 0 0 0.75rem; }
  .soft { margin: 0.75rem 0 0; font-size: 0.82rem; color: var(--ink-soft); }
  .actions { display: flex; justify-content: flex-end; gap: 0.5rem; margin-top: 1rem; }
</style>
