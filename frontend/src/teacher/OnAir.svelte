<script lang="ts">
  import { Broadcast, Service, type DeviceView } from "../../bindings/derslik/internal/teacher";
  import type { Classroom } from "./classroom.svelte";

  let { room, devices, broadcast, boardOpen, onboard }: {
    room: Classroom;
    devices: DeviceView[];
    broadcast: Broadcast;
    boardOpen: boolean;
    onboard: () => void;
  } = $props();

  const board = $derived(broadcast === Broadcast.BroadcastBoard);
  const shown = $derived(devices.find((d) => d.presenting));

  // The student whose screen it is does not get it.
  const online = $derived(devices.filter((d) => d.status !== "offline" && d.status !== "update" && !d.presenting).length);
  const showing = $derived(devices.filter((d) => d.showing).length);
  const text = $derived(
    broadcast === Broadcast.BroadcastFailed
      ? "Ekran görüntünüz şu anda alınamıyor. Bir Windows onay penceresi açıksa kapatın."
      : shown
        ? `${shown.name} ekranı ${online} bilgisayardan ${devices.filter((d) => d.showing).length} tanesinde açık.`
        : online === 0
        ? `Bağlı bilgisayar yok. Bağlanan olunca ${board ? "beyaz tahta" : "ekranınız"} orada açılır.`
        : board
          ? `Beyaz tahta bağlı ${online} bilgisayardan ${showing} tanesinde açık.`
          : `Ekranınız bağlı ${online} bilgisayardan ${showing} tanesinde açık. Bu pencere yayında görünmez.`,
  );
</script>

<div class="on-air">
  <i aria-hidden="true"></i>
  <p role="status">{text}</p>
  <!-- On the open board the toolbar has its own stop button. -->
  {#if shown}
    <button onclick={() => room.run(() => Service.StopBroadcast())}>Göstermeyi bitir</button>
  {:else if !board}
    <button onclick={() => room.run(() => Service.StopBroadcast())}>Yayını bitir</button>
  {:else if !boardOpen}
    <button class="back" onclick={onboard}>Tahtaya dön</button>
    <button onclick={() => room.run(() => Service.StopBroadcast())}>Paylaşımı bitir</button>
  {/if}
</div>

<style>
  .on-air {
    display: flex;
    align-items: center;
    gap: 0.75rem;
    padding: 0.5rem 1.5rem;
    background: #fff;
    border-bottom: 1px solid var(--line);
  }
  i { width: 0.8rem; height: 0.8rem; border-radius: 50%; background: var(--alarm); }
  p { flex: 1; min-width: 0; font-weight: 600; }
  button { border-color: var(--alarm); color: var(--alarm); font-weight: 650; }
  button.back { border-color: var(--line); color: var(--board); }
</style>
