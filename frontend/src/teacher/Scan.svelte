<script lang="ts">
  import { onMount } from "svelte";
  import { SvelteSet } from "svelte/reactivity";
  import { AskState, type NearbyDevice } from "../../bindings/derslik/internal/teacher";
  import Dialog from "../shared/Dialog.svelte";
  import { Adding, pending } from "./adding.svelte";

  let { fingerprint, onclose }: { fingerprint: string; onclose: () => void } = $props();

  const adding = new Adding();
  // Student computers call every second, so a few seconds show them all.
  const scanTime = 3000;
  let scanning = $state(true);
  let scanEnd: ReturnType<typeof setTimeout>;

  type Tab = "new" | "known" | "all";
  let tab = $state<Tab>("new");
  let query = $state("");
  const chosen = new SvelteSet<string>();

  // A computer is new until it is in the device list.
  const isNew = (d: NearbyDevice) => !d.known && d.state !== AskState.AskAdded;
  // Asking makes sense for computers that are not connected and run this version.
  const askable = (d: NearbyDevice) => !d.online && !d.outdated && d.state !== AskState.AskAdded && !pending(d.state);

  const counts = $derived({
    new: adding.devices.filter(isNew).length,
    known: adding.devices.filter((d) => !isNew(d)).length,
    all: adding.devices.length,
  });
  const shown = $derived.by(() => {
    const q = query.trim().toLocaleLowerCase("tr");
    return adding.devices.filter(
      (d) =>
        (tab === "all" || (tab === "new") === isNew(d)) &&
        (q === "" || d.hostname.toLocaleLowerCase("tr").includes(q) || d.address.includes(q)),
    );
  });
  const choosable = $derived(shown.filter(askable));
  // A computer that is gone or already asked drops out of the choice by itself.
  const picked = $derived(choosable.filter((d) => chosen.has(d.id)));
  const allPicked = $derived(choosable.length > 0 && picked.length === choosable.length);

  const asked = $derived.by(() => {
    let added = 0, waiting = 0, refused = 0;
    for (const d of adding.devices) {
      if (d.state === AskState.AskAdded) added++;
      else if (pending(d.state)) waiting++;
      else if (d.state === AskState.AskRejected || d.state === AskState.AskFailed) refused++;
    }
    return { added, waiting, refused };
  });

  const tabs: { value: Tab; name: string }[] = [
    { value: "new", name: "Yeni" },
    { value: "known", name: "Listede" },
    { value: "all", name: "Hepsi" },
  ];

  function status(d: NearbyDevice): { text: string; tone: "" | "good" | "busy" | "bad" } {
    switch (d.state) {
      case AskState.AskWaiting:
        return { text: "Onay bekleniyor…", tone: "busy" };
      case AskState.AskApproved:
        return { text: "Onaylandı, kaydediliyor…", tone: "busy" };
      case AskState.AskRejected:
        return { text: "Onaylanmadı", tone: "bad" };
      case AskState.AskFailed:
        return { text: "Kaydedilemedi, yeniden deneyin", tone: "bad" };
      case AskState.AskAdded:
        return { text: "Eklendi", tone: "good" };
    }
    if (d.outdated) return { text: "Sürümü farklı, güncelleyin", tone: "bad" };
    if (d.online) return { text: "Listede, bağlı", tone: "good" };
    if (d.known) return { text: "Listede, bağlı değil", tone: "" };
    return { text: "Listede yok", tone: "" };
  }

  function toggleAll() {
    if (allPicked) for (const d of choosable) chosen.delete(d.id);
    else for (const d of choosable) chosen.add(d.id);
  }

  function toggle(id: string) {
    if (chosen.has(id)) chosen.delete(id);
    else chosen.add(id);
  }

  async function connect() {
    const ids = picked.map((d) => d.id);
    chosen.clear();
    await adding.connectMany(ids);
  }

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

<Dialog title="Ağdaki bilgisayarlar" {onclose} wide>
  <p class="soft summary" role="status">
    {#if adding.devices.length > 0}
      {adding.devices.length} bilgisayar bulundu, {counts.new} tanesi listenizde yok.
      {#if asked.added + asked.waiting + asked.refused > 0}
        <strong>{asked.added} eklendi, {asked.waiting} onay bekliyor{asked.refused > 0 ? `, ${asked.refused} onaylanmadı` : ""}.</strong>
      {/if}
    {:else if scanning}Ağ taranıyor…
    {:else}Bilgisayar bulunamadı. Öğrenci bilgisayarları açık ve bu bilgisayarla aynı ağda olmalı, öğrenci programı kurulu olmalı.{/if}
  </p>

  {#if adding.devices.length > 0}
    <div class="bar">
      <div class="tabs" role="radiogroup" aria-label="Gösterilenler">
        {#each tabs as t (t.value)}
          <button role="radio" aria-checked={tab === t.value} class={{ on: tab === t.value }} onclick={() => (tab = t.value)}>
            {t.name} <span>{counts[t.value]}</span>
          </button>
        {/each}
      </div>
      <input type="search" bind:value={query} placeholder="Ad veya IP ara" aria-label="Ad veya IP ara" />
    </div>

    <div class="table">
      <table>
        <thead>
          <tr>
            <th class="pick">
              <input type="checkbox" checked={allPicked} indeterminate={picked.length > 0 && !allPicked}
                disabled={choosable.length === 0} onchange={toggleAll} aria-label="Gösterilenlerin tümünü seç" />
            </th>
            <th>Ad</th>
            <th>IP adresi</th>
            <th>Durum</th>
          </tr>
        </thead>
        <tbody>
          {#each shown as d (d.id)}
            {@const s = status(d)}
            <tr class={{ chosen: chosen.has(d.id) && askable(d) }}>
              <td class="pick">
                <input type="checkbox" id="pick-{d.id}" checked={chosen.has(d.id) && askable(d)} disabled={!askable(d)}
                  onchange={() => toggle(d.id)} />
              </td>
              <td><label for="pick-{d.id}">{d.hostname}</label></td>
              <td class="ip">{d.address}</td>
              <td class={["state", s.tone]}>{s.text}</td>
            </tr>
          {:else}
            <tr><td colspan="4" class="soft none">
              {query ? "Aramaya uyan bilgisayar yok." : tab === "new" ? "Yeni bilgisayar yok. Hepsi listenizde." : "Bu bölümde bilgisayar yok."}
            </td></tr>
          {/each}
        </tbody>
      </table>
    </div>
  {/if}

  <p class="error" role="alert">{adding.error}</p>
  <p class="soft">
    Her öğrencinin ekranında onay sorusu çıkar; onaylananlar listenize eklenir. Bu pencere açık kaldıkça istekler geçerlidir.
    Bu bilgisayarın parmak izi: <span class="print">{fingerprint}</span>
  </p>
  <div class="end">
    <button onclick={scan} disabled={scanning}>{scanning ? "Taranıyor…" : "Yeniden tara"}</button>
    <span class="gap"></span>
    <button onclick={onclose}>Bitti</button>
    <button class="primary" onclick={connect} disabled={picked.length === 0}>
      {picked.length > 0 ? `Seçilen ${picked.length} bilgisayara bağlan` : "Seçilenlere bağlan"}
    </button>
  </div>
</Dialog>

<style>
  .summary strong { color: var(--board); }
  .bar { display: flex; flex-wrap: wrap; align-items: center; gap: 0.75rem; margin: 0.75rem 0 0.5rem; }
  .tabs { display: flex; gap: 0.25rem; }
  .tabs button { padding: 0.3rem 0.75rem; }
  .tabs button.on { background: var(--board); border-color: var(--board); color: #fff; }
  .tabs span { margin-left: 0.25rem; font-variant-numeric: tabular-nums; opacity: 0.75; }
  input[type="search"] { flex: 1; min-width: 12rem; }

  .table { max-height: min(55vh, 32rem); overflow: auto; border: 1px solid var(--line); border-radius: 6px; background: #fff; }
  table { width: 100%; border-collapse: collapse; }
  th, td { padding: 0.35rem 0.75rem; text-align: left; border-bottom: 1px solid var(--line); }
  th { position: sticky; top: 0; z-index: 1; background: #fff; font-size: 0.85rem; font-weight: 650; }
  tbody tr:last-child td { border-bottom: none; }
  tr.chosen { background: color-mix(in srgb, var(--board) 8%, #fff); }
  .pick { width: 2.25rem; padding-right: 0; }
  .pick input { width: 1.05rem; height: 1.05rem; margin: 0; vertical-align: middle; }
  label { display: block; font-weight: 600; overflow-wrap: anywhere; cursor: pointer; }
  .ip { font-variant-numeric: tabular-nums; white-space: nowrap; }
  .state { font-size: 0.9rem; }
  .state.good { color: var(--board); font-weight: 600; }
  .state.busy { color: var(--board); }
  .state.bad { color: var(--alarm); }
  .none { padding: 1rem 0.75rem; text-align: center; }

  .print { white-space: nowrap; font-variant-numeric: tabular-nums; user-select: text; }
  .end { display: flex; align-items: center; gap: 0.5rem; margin-top: 1rem; }
  .gap { flex: 1; }
</style>
