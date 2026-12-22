<script lang="ts">
  import { OnlinePhase, Service, type OnlineView } from "../../bindings/derslik/internal/teacher";
  import Dialog from "../shared/Dialog.svelte";
  import type { Classroom } from "./classroom.svelte";
  import Notes from "./Notes.svelte";

  let { room, view, onclose }: { room: Classroom; view: OnlineView; onclose: () => void } = $props();

  const downloading = $derived(view.phase === OnlinePhase.OnlineDownloading);
  const failed = $derived(view.phase === OnlinePhase.OnlineFailed);
</script>

<Dialog title="Yeni sürüm var: {view.latest}" {onclose}>
  {#if view.portable}
    <p>Taşınabilir sürüm kendini güncellemez. Yeni Sinif-Ogretmen dosyasını şu adresten indirin:</p>
    <p class="page">{view.page}</p>
    <Notes title="Yeni sürümde" text={view.notesVersion === view.latest ? view.notes : ""} />
    <div class="actions"><button class="primary" onclick={onclose}>Kapat</button></div>
  {:else}
    <p>Program kapanıp yeni sürümle yeniden açılacak. Öğrenciler bağlandıklarında kendiliğinden güncellenir.</p>
    <Notes title="Yeni sürümde" text={view.notesVersion === view.latest ? view.notes : ""} />
    {#if downloading}
      <p class="progress" role="status">İndiriliyor… %{view.percent}</p>
      <progress max="100" value={view.percent}></progress>
    {:else if failed}
      <p class="error" role="alert">{view.error}</p>
    {/if}
    <div class="actions">
      <button onclick={onclose} disabled={downloading}>Sonra</button>
      <button class="primary" onclick={() => room.run(() => Service.InstallOnline())} disabled={downloading}>
        {failed ? "Yeniden dene" : "Güncelle"}
      </button>
    </div>
  {/if}
</Dialog>

<style>
  p { margin: 0.5rem 0; }
  .page { user-select: text; font-family: inherit; overflow-wrap: anywhere; color: var(--ink-soft); }
  .progress { font-variant-numeric: tabular-nums; }
  progress { width: 100%; }
  .actions { display: flex; justify-content: flex-end; gap: 0.5rem; margin-top: 1rem; }
</style>
