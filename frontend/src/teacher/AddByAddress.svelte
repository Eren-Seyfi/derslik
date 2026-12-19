<script lang="ts">
  import { onMount, tick } from "svelte";
  import { AskState, Service } from "../../bindings/derslik/internal/teacher";
  import Dialog from "../shared/Dialog.svelte";
  import { messageOf } from "../shared/errors";
  import { Adding, pending, progress } from "./adding.svelte";

  let { onclose }: { onclose: () => void } = $props();

  const adding = new Adding();
  let address = $state("");
  let searching = $state(false);
  let asked = $state(""); // id of the computer that got the request
  let field: HTMLInputElement;

  const device = $derived(adding.devices.find((d) => d.id === asked));
  const busy = $derived(searching || (device !== undefined && pending(device.state)));

  onMount(() => {
    field.focus();
    return adding.open();
  });

  async function submit(event: SubmitEvent) {
    event.preventDefault();
    if (busy) return;
    searching = true;
    asked = "";
    adding.error = "";
    try {
      asked = await Service.ConnectAddress(address);
      adding.devices = await Service.Nearby();
    } catch (e) {
      adding.error = messageOf(e);
    }
    searching = false;
    if (adding.error) {
      await tick();
      field.select();
    }
  }
</script>

<Dialog title="Cihaz ekle" {onclose}>
  <form onsubmit={submit}>
    <label for="target">Öğrenci bilgisayarının IP adresi</label>
    <input id="target" bind:value={address} bind:this={field} readonly={busy} required
      placeholder="192.168.1.25" autocomplete="off" spellcheck="false" aria-describedby="target-status" />
    <p id="target-status" role="status"
      class={{ error: adding.error !== "" || device?.state === AskState.AskRejected || device?.state === AskState.AskFailed }}>
      {#if searching}Bilgisayar aranıyor…
      {:else if adding.error}{adding.error}
      {:else if device?.state}<strong>{device.hostname}</strong>: {progress(device.state)}
      {:else}Onay kutusu bu bilgisayarın ekranında çıkar.{/if}
    </p>
    <div class="end">
      <button type="button" onclick={onclose}>Kapat</button>
      <button class="primary" disabled={busy}>Bağlantı isteği gönder</button>
    </div>
  </form>
</Dialog>

<style>
  form { display: grid; gap: 0.4rem; margin-top: 0.75rem; }
  label { font-weight: 600; }
  input { width: 100%; min-width: 0; font-size: 1.4rem; font-variant-numeric: tabular-nums; }
  #target-status { min-height: 4.5rem; }
  .end { display: flex; justify-content: flex-end; gap: 0.5rem; }
</style>
