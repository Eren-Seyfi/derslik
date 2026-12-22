<script lang="ts">
  import { OnlinePhase, Service } from "../../bindings/derslik/internal/teacher";
  import Dialog from "../shared/Dialog.svelte";
  import type { Classroom } from "./classroom.svelte";
  import { newer, studentSummary } from "./info";

  let { room, onclose }: { room: Classroom; onclose: () => void } = $props();

  const view = $derived(room.update);
  const online = $derived(room.online);
  // A newer version from GitHub that can be installed from here.
  const fromGitHub = $derived(
    !!online && !online.portable && (online.phase === OnlinePhase.OnlineAvailable || online.phase === OnlinePhase.OnlineFailed),
  );
  // The file can be handed out only at this computer's own version.
  const canHandOut = $derived(!!view && view.package === view.own);
  const old = $derived(
    view ? Object.entries(view.students).some(([v, n = 0]) => n > 0 && newer(view.own, v)) : false,
  );
  let busy = $state(false);
  let installing = $state(false);

  async function act(command: () => Promise<unknown>) {
    busy = true;
    await room.run(command);
    busy = false;
  }

  async function install() {
    busy = true;
    installing = await room.run(() => Service.InstallUpdate());
    busy = false;
  }
</script>

<Dialog title="Bilgi" {onclose}>
  {#if view}
    <section>
      <h3>Bu bilgisayar</h3>
      <p class="version">Sürüm {view.own}</p>
      {#if online?.phase === OnlinePhase.OnlineInstalling || installing}
        <p>Program kapanıp yeniden açılacak.</p>
      {:else if online?.phase === OnlinePhase.OnlineDownloading}
        <p class="new">Yeni sürüm indiriliyor: {online.latest} (%{online.percent})</p>
      {:else if fromGitHub && online}
        <p class="new">Yeni sürüm var: {online.latest}</p>
        {#if online.error}<p class="error" role="alert">{online.error}</p>{/if}
        <button class="primary" onclick={() => act(() => Service.InstallOnline())} disabled={busy}>Güncelle</button>
        <p class="soft">Program kapanıp yeni sürümle yeniden açılacak.</p>
      {:else if view.canInstall}
        <p class="new">Yeni sürüm hazır: {view.package}</p>
        <button class="primary" onclick={install} disabled={busy}>Bu bilgisayarı güncelle</button>
        <p class="soft">Program kapanıp yeni sürümle yeniden açılacak.</p>
      {:else if view.portable}
        <p class="soft">Taşınabilir sürüm kendini güncellemez. Yeni Ogretmen.exe dosyasını kullanın.</p>
        {#if online?.latest}<p class="soft">Yeni sürüm {online.latest}: {online.page}</p>{/if}
      {:else}
        <p class="current">Güncel</p>
      {/if}
      {#if online?.lastFailure}
        <p class="error">Son güncelleme başarısız: {online.lastFailure}</p>
      {/if}
      {#if online && !online.portable}
        <label class="switch">
          <input type="checkbox" role="switch" checked={online.auto} disabled={busy}
            onchange={(e) => act(() => Service.SetAutoUpdate(e.currentTarget.checked))} />
          Otomatik güncelleme
        </label>
        <p class="soft">Yeni sürüm açılışta sormadan kurulur.</p>
      {/if}
    </section>

    <section>
      <h3>Öğrenciler</h3>
      <p>{studentSummary(view.students, view.own)}</p>
      {#if !view.enabled}
        <p class="soft">Bu sürüm güncelleme dosyası kabul etmiyor.</p>
      {:else if !canHandOut}
        <p class="soft">Öğrencileri güncellemek için bu bilgisayarın sürümündeki ({view.own}) güncelleme dosyasını seçin.</p>
      {:else if view.busy}
        <p class="soft">{view.busy}</p>
      {/if}
      {#if room.error}<p class="error" role="alert">{room.error}</p>{/if}
      <div class="actions">
        <button onclick={() => act(() => Service.ChooseUpdate())} disabled={busy || !view.enabled}>Güncelleme dosyası seç…</button>
        <button class="primary" onclick={() => act(() => Service.UpdateStudents())} disabled={busy || !canHandOut || !!view.busy || !old}>
          Öğrencileri güncelle
        </button>
      </div>
    </section>
  {/if}
  <div class="close"><button onclick={onclose}>Kapat</button></div>
</Dialog>

<style>
  section { margin-top: 1rem; padding: 0.9rem 1rem; border: 1px solid var(--line); border-radius: 8px; background: #fff; }
  h3 { margin: 0 0 0.35rem; font-size: 0.95rem; color: var(--ink-soft); font-weight: 600; }
  p { margin: 0.25rem 0; }
  .version { font-size: 1.25rem; font-weight: 650; font-variant-numeric: tabular-nums; }
  .current { color: var(--on); font-weight: 600; }
  .new { color: var(--board); font-weight: 600; }
  .soft { font-size: 0.85rem; color: var(--ink-soft); }
  section > button { margin-top: 0.5rem; }
  .actions { display: flex; flex-wrap: wrap; justify-content: flex-end; gap: 0.5rem; margin-top: 0.75rem; }
  .switch { display: flex; align-items: center; gap: 0.5rem; margin-top: 0.9rem; font-weight: 600; }
  .switch input { width: 1.1rem; height: 1.1rem; }
  .close { display: flex; justify-content: flex-end; margin-top: 1rem; }
</style>
