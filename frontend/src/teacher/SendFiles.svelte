<script lang="ts">
  import { untrack } from "svelte";
  import { Service, type FilesView, type Pick } from "../../bindings/derslik/internal/teacher";
  import Dialog from "../shared/Dialog.svelte";
  import { messageOf } from "../shared/errors";

  let { files, online, onclose }: { files: FilesView; online: number; onclose: () => void } = $props();

  let picks = $state.raw<Pick[]>([]);
  let busy = $state(false);
  let error = $state("");
  // Opened during a sending, or once this dialog sent something, the outcome
  // stays on screen after it ends.
  let sent = $state(untrack(() => files.active));

  const total = $derived(picks.reduce((n, p) => n + p.bytes, 0));
  const count = $derived(picks.reduce((n, p) => n + p.files, 0));

  const number = new Intl.NumberFormat("tr-TR", { maximumFractionDigits: 1 });
  function size(bytes: number): string {
    if (bytes >= 1 << 30) return `${number.format(bytes / (1 << 30))} GB`;
    if (bytes >= 1 << 20) return `${number.format(bytes / (1 << 20))} MB`;
    return `${number.format(Math.ceil(bytes / 1024))} KB`;
  }

  async function choose(folder: boolean) {
    error = "";
    busy = true;
    try {
      const chosen = await Service.ChooseFiles(folder);
      const known = new Set(picks.map((p) => p.path));
      picks = [...picks, ...chosen.filter((p) => !known.has(p.path))];
    } catch (e) {
      error = messageOf(e);
    }
    busy = false;
  }

  async function send() {
    error = "";
    busy = true;
    try {
      await Service.SendFiles(picks.map((p) => p.path));
      sent = true;
      picks = [];
    } catch (e) {
      error = messageOf(e);
    }
    busy = false;
  }

  async function stop() {
    try {
      await Service.CancelFiles();
    } catch (e) {
      error = messageOf(e);
    }
  }
</script>

{#if sent}
  <Dialog title={files.active ? "Dosyalar gönderiliyor" : "Gönderim bitti"} {onclose}>
    <p><strong>{files.name}</strong>, {size(files.bytes)}</p>
    <p class="tally" role="status">
      {files.sent} öğrenci aldı{#if files.sending > 0}, {files.sending} öğrenciye gidiyor{/if}{#if files.failed > 0},
        <span class="error">{files.failed} öğrenci alamadı</span>{/if}.
    </p>
    {#if files.failed > 0}<p class="soft">Alamayanların nedeni kartlarında yazıyor.</p>{/if}
    <p class="error" role="alert">{error}</p>
    <div class="actions">
      {#if files.active}
        <button onclick={stop}>Gönderimi durdur</button>
        <button class="primary" onclick={onclose}>Arka planda sürsün</button>
      {:else}
        <button onclick={() => (sent = false)}>Başka dosya gönder</button>
        <button class="primary" onclick={onclose}>Bitti</button>
      {/if}
    </div>
  </Dialog>
{:else}
  <Dialog title="Dosya gönder" {onclose}>
    <p>Seçtikleriniz bağlı her öğrencinin <strong>Belgeler › Sınıf</strong> klasörüne kaydedilir. Öğrencinin bilgisayarında hiçbir dosya kendiliğinden açılmaz.</p>
    <div class="pickers">
      <button onclick={() => choose(false)} disabled={busy}>Dosya seç…</button>
      <button onclick={() => choose(true)} disabled={busy}>Klasör seç…</button>
    </div>
    {#if picks.length > 0}
      <ul>
        {#each picks as pick (pick.path)}
          <li>
            <svg viewBox="0 0 24 24" aria-hidden="true">
              {#if pick.dir}<path d="M3 7.5V18a1.5 1.5 0 0 0 1.5 1.5h15A1.5 1.5 0 0 0 21 18V9a1.5 1.5 0 0 0-1.5-1.5h-7.2L10.5 5H4.5A1.5 1.5 0 0 0 3 6.5Z" />
              {:else}<path d="M6 3.5h8l4 4V20a.5.5 0 0 1-.5.5h-11A.5.5 0 0 1 6 20Z" /><path d="M14 3.5v4h4" />{/if}
            </svg>
            <span class="name" title={pick.path}>{pick.name}</span>
            <span class="soft">{pick.dir ? `${pick.files} dosya, ${size(pick.bytes)}` : size(pick.bytes)}</span>
            <button class="remove" aria-label="{pick.name} listeden çıkar" onclick={() => (picks = picks.filter((p) => p !== pick))}>
              <svg viewBox="0 0 24 24" aria-hidden="true"><path d="M6 6l12 12M18 6 6 18" /></svg>
            </button>
          </li>
        {/each}
      </ul>
      <p class="soft">Toplam {count} dosya, {size(total)}</p>
    {/if}
    <p class="error" role="alert">{error || (online === 0 ? "Bağlı öğrenci yok." : "")}</p>
    <div class="actions">
      <button onclick={onclose}>Vazgeç</button>
      <button class="primary" onclick={send} disabled={busy || picks.length === 0 || online === 0}>
        {online > 0 ? `${online} öğrenciye gönder` : "Gönder"}
      </button>
    </div>
  </Dialog>
{/if}

<style>
  p { margin: 0.5rem 0; }
  .pickers { display: flex; gap: 0.5rem; margin: 0.75rem 0; }
  ul { list-style: none; margin: 0; padding: 0; border: 1px solid var(--line); border-radius: 8px; background: #fff; max-height: 14rem; overflow: auto; }
  li { display: flex; align-items: center; gap: 0.6rem; padding: 0.4rem 0.4rem 0.4rem 0.7rem; }
  li + li { border-top: 1px solid var(--line); }
  li svg { width: 1.2rem; flex: none; fill: none; stroke: var(--board); stroke-width: 1.7; stroke-linejoin: round; stroke-linecap: round; }
  .name { flex: 1; min-width: 0; overflow: hidden; text-overflow: ellipsis; white-space: nowrap; font-weight: 600; }
  li .soft { font-size: 0.85rem; white-space: nowrap; }
  .remove { display: grid; place-items: center; padding: 0.3rem; border-color: transparent; background: none; }
  .remove svg { width: 1rem; stroke: var(--ink-soft); }
  .tally { font-size: 1.05rem; }
  .error { min-height: 1.5rem; }
  .actions { display: flex; justify-content: flex-end; gap: 0.5rem; margin-top: 0.5rem; }
</style>
