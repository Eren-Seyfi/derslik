<script lang="ts">
  import { Broadcast, Service, type DeviceView } from "../../bindings/derslik/internal/teacher";
  import type { Classroom } from "./classroom.svelte";

  let { room, devices, broadcast }: { room: Classroom; devices: DeviceView[]; broadcast: Broadcast } = $props();

  const online = $derived(devices.filter((d) => d.status !== "offline" && d.status !== "update").length);
  const showing = $derived(devices.filter((d) => d.showing).length);
  const text = $derived(
    broadcast === Broadcast.BroadcastFailed
      ? "Ekran görüntünüz şu anda alınamıyor. Bir Windows onay penceresi açıksa kapatın."
      : online === 0
        ? "Bağlı bilgisayar yok. Bağlanan olunca ekranınız orada açılır."
        : `Ekranınız bağlı ${online} bilgisayardan ${showing} tanesinde açık. Bu pencere yayında görünmez.`,
  );
</script>

<div class="on-air">
  <i aria-hidden="true"></i>
  <p role="status">{text}</p>
  <button onclick={() => room.run(() => Service.StopBroadcast())}>Yayını bitir</button>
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
</style>
