<script lang="ts">
  import type { DeviceView } from "../../bindings/derslik/internal/teacher";
  import Dialog from "../shared/Dialog.svelte";
  import { tileUpdate } from "./info";
  import { dated, seen } from "./when";

  let { device, error, onrename, onremove, onclose }: {
    device: DeviceView;
    error: string;
    onrename: (name: string) => Promise<boolean>;
    onremove: () => void;
    onclose: () => void;
  } = $props();

  // The form starts from the name at opening; later changes from Go do not
  // overwrite what is being typed.
  // svelte-ignore state_referenced_locally
  let name = $state(device.name);
  let saving = $state(false);
  const id = $props.id();

  const on = $derived(device.status !== "offline" && device.status !== "update");
  const updating = $derived(tileUpdate(device.update));

  async function save(event: SubmitEvent) {
    event.preventDefault();
    const next = name.trim();
    if (next === "" || next === device.name) return onclose();
    saving = true;
    const ok = await onrename(next);
    saving = false;
    if (ok) onclose();
  }
</script>

<Dialog title="Cihazı düzenle" {onclose}>
  <form onsubmit={save}>
    <label for={id}>Kartta görünen ad</label>
    <input {id} bind:value={name} maxlength="64" required />
    {#if name.trim() !== device.hostname}
      <button type="button" class="link" onclick={() => (name = device.hostname)}>
        Kullanıcı adına döndür ({device.hostname})
      </button>
    {/if}

    {#if error}<p class="error" role="alert">{error}</p>{/if}

    <dl>
      <dt>Durum</dt>
      <dd class={{ on }}>{on ? "Çevrimiçi" : device.status === "update" ? "Güncelleme gerekli" : "Çevrimdışı"}</dd>
      <dt>Kullanıcı</dt>
      <dd>{device.hostname}</dd>
      <dt>Sürüm</dt>
      <dd>{device.version || "Henüz bilinmiyor"}</dd>
      {#if updating}
        <dt>Güncelleme</dt>
        <dd class={{ failed: device.update.state === "failed" }}>{updating}</dd>
      {/if}
      <dt>IP adresi</dt>
      <dd>{device.address || "Henüz bilinmiyor"}</dd>
      {#if !on && device.seenAt > 0}
        <dt>Son görülme</dt>
        <dd>{seen(device.seenAt)}</dd>
      {/if}
      <dt>Eklenme</dt>
      <dd>{dated(device.pairedAt)}</dd>
      <dt>Parmak izi</dt>
      <dd class="print">{device.print}</dd>
    </dl>

    <div class="actions">
      <button type="button" class="remove" onclick={onremove}>Cihazı sil</button>
      <button type="button" onclick={onclose}>Vazgeç</button>
      <button type="submit" class="primary" disabled={saving}>Kaydet</button>
    </div>
  </form>
</Dialog>

<style>
  form { display: grid; gap: 0.35rem; margin-top: 0.75rem; }
  label { font-weight: 600; }
  input { width: 100%; }
  .link { justify-self: start; padding: 0; border: none; background: none; color: var(--board); text-decoration: underline; font-size: 0.85rem; }
  dl {
    display: grid;
    grid-template-columns: max-content 1fr;
    gap: 0.3rem 1rem;
    margin: 0.9rem 0 1.1rem;
    padding: 0.8rem 0.9rem;
    border: 1px solid var(--line);
    border-radius: 8px;
    background: #fff;
    font-size: 0.9rem;
  }
  dt { color: var(--ink-soft); }
  dd { margin: 0; min-width: 0; overflow-wrap: anywhere; }
  dd.on { color: var(--on); font-weight: 600; }
  dd.failed { color: var(--alarm); }
  .print { font-variant-numeric: tabular-nums; }
  .actions { display: flex; gap: 0.5rem; }
  .remove { margin-right: auto; border-color: var(--alarm); background: none; color: var(--alarm); }
</style>
