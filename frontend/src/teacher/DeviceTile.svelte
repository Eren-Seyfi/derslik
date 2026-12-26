<script lang="ts">
  import { DeviceFiles, DeviceLock, type DeviceView } from "../../bindings/derslik/internal/teacher";
  import { tileUpdate } from "./info";
  import { seen } from "./when";

  let { device, picture, onenlarge, onpresent, ondismiss, onedit, onmove, onlower, onchat }: {
    device: DeviceView;
    picture: number;
    onenlarge: () => void;
    onpresent: () => void;
    ondismiss: () => void;
    onedit: () => void;
    onmove: (step: number) => void;
    onlower: () => void;
    onchat: () => void;
  } = $props();

  const states: Record<string, string> = {
    online: "Çevrimiçi",
    starting: "Çevrimiçi, ekran bekleniyor",
    watching: "İzleniyor",
    update: "Güncelleme gerekli",
    problem: "Görüntü alınamıyor",
  };

  const live = $derived(device.status === "watching" && picture > 0);
  const on = $derived(device.status !== "offline" && device.status !== "update");
  const filesReasons: Record<string, string> = {
    no_space: "diskte yer yok",
    write_failed: "kaydedilemedi",
    disconnected: "bağlantı koptu",
    no_answer: "yanıt vermedi",
  };

  const lockFailed = $derived(device.lock === DeviceLock.DeviceLockFailed);
  const filesFailed = $derived(device.files === DeviceFiles.FilesFailed);
  const updating = $derived(tileUpdate(device.update));
  const failed = $derived(lockFailed || filesFailed || device.update.state === "failed");
  const filesReason = $derived(filesReasons[device.filesReason] ?? device.filesReason);
  const state = $derived.by(() => {
    if (device.status === "offline") {
      return device.seenAt > 0 ? `Çevrimdışı · son görülme ${seen(device.seenAt)}` : "Henüz bağlanmadı";
    }
    if (updating) return updating;
    if (lockFailed) return "Kilitlenemedi";
    if (filesFailed) return `Dosya alınamadı: ${filesReason}`;
    let text = states[device.status];
    if (device.presenting) text = "Sınıfa gösteriliyor";
    if (device.lock === DeviceLock.DeviceLocked) text += " · kilitli";
    if (device.lock === DeviceLock.DeviceLocking) text += " · kilitleniyor…";
    if (device.files === DeviceFiles.FilesSending) text += ` · dosya %${device.filesPercent}`;
    return text;
  });
  const screenText = $derived.by(() => {
    switch (device.status) {
      case "offline": return "Bilgisayar kapalı ya da program açık değil";
      case "update": return device.update.state === "sending" ? "Güncelleme gönderiliyor" : "Bu bilgisayardaki programı güncelleyin";
      case "problem": return "Görüntü alınamıyor, yeniden denenecek";
      case "starting": return "Ekran bekleniyor";
      default: return "Ders başlayınca ekran burada görünür";
    }
  });

  function keys(event: KeyboardEvent) {
    if (!event.altKey || (event.key !== "ArrowLeft" && event.key !== "ArrowRight")) return;
    event.preventDefault();
    onmove(event.key === "ArrowLeft" ? -1 : 1);
  }
</script>

<article class={[device.status, { on, failed, presenting: device.presenting }]}>
  {#if live}
    <button class="screen" onclick={onenlarge} title="Büyüt" aria-label={`${device.name} ekranını büyüt`}>
      <img src={`/frames/${device.id}?s=${picture}`} alt="" draggable="false" />
    </button>
  {:else}
    <div class="screen"><span>{screenText}</span></div>
  {/if}
  {#if device.wantsToPresent}
    <div class="asks" role="status">
      <p>Ekranını sınıfa göstermek istiyor</p>
      <button class="yes" onclick={onpresent} disabled={device.status !== "watching"}
        title={device.status === "watching" ? "" : "Önce dersi başlatın"}>Göster</button>
      <button onclick={ondismiss}>Hayır</button>
    </div>
  {/if}
  {#if device.handUp}
    <div class="asks hand" role="status">
      <p>✋ Söz istiyor</p>
      <button class="yes" onclick={onlower}>Söz ver</button>
    </div>
  {/if}
  {#if device.unread > 0}
    <div class="asks mail" role="status">
      <p>{device.unread} yeni mesaj</p>
      <button onclick={onchat}>Oku</button>
    </div>
  {/if}
  <div class="body">
    <div class="text">
      <p class="state" role="status"><i aria-hidden="true"></i>{state}</p>
      <h3 title={device.name}>{device.name}</h3>
      <p class="address">{device.address || "IP adresi henüz bilinmiyor"}{#if device.version}<span class="version">sürüm {device.version}</span>{/if}</p>
    </div>
    <button class="edit" onclick={onedit} onkeydown={keys} aria-label={`${device.name} cihazını düzenle`}
      title="Düzenle. Sırayı değiştirmek için kartı sürükleyin veya Alt ile ok tuşlarını kullanın.">
      <svg viewBox="0 0 24 24" aria-hidden="true"><path d="M4 20h4L19 9l-4-4L4 16v4zM13.5 6.5l4 4" /></svg>
    </button>
  </div>
</article>

<style>
  article {
    overflow: hidden;
    border: 1px solid var(--line);
    border-radius: 8px;
    background: #fff;
  }
  article.watching { border-color: var(--chalk); box-shadow: 0 0 0 2px var(--chalk); }
  article.update, article.problem { border-color: var(--alarm); }
  article.presenting { border-color: var(--board); box-shadow: 0 0 0 3px var(--board); }

  .asks { display: flex; align-items: center; gap: 0.4rem; padding: 0.45rem 0.6rem; background: #f6ecc8; }
  .asks p { flex: 1; min-width: 0; margin: 0; font-size: 0.85rem; font-weight: 650; }
  .asks button { padding: 0.2rem 0.6rem; font-size: 0.85rem; }
  .asks .yes { background: var(--board); border-color: var(--board); color: #fff; }
  .asks.mail { background: #e1ecf8; }

  .screen {
    width: 100%;
    padding: 0;
    aspect-ratio: 16 / 9;
    display: grid;
    place-items: center;
    overflow: hidden;
    border: none;
    border-radius: 0;
    background: var(--screen);
    color: #c9d3cd;
    font-size: 0.85rem;
    text-align: center;
  }
  button.screen:hover { outline: 3px solid var(--board); outline-offset: -3px; }
  .offline .screen, .update .screen { background: #e6ebe7; color: var(--ink-soft); }
  .screen span { padding: 0 1rem; }
  img { width: 100%; height: 100%; object-fit: contain; display: block; }

  .body { display: flex; align-items: flex-start; gap: 0.5rem; padding: 0.6rem 0.5rem 0.7rem 0.8rem; }
  .text { flex: 1; min-width: 0; }
  .state { display: flex; align-items: center; gap: 0.4rem; margin: 0; font-size: 0.8rem; color: var(--ink-soft); }
  i { flex: none; width: 0.55rem; height: 0.55rem; border-radius: 50%; background: #a9b4ad; }
  .on i { background: var(--on); }
  .on .state { color: var(--on); font-weight: 600; }
  .watching .state { color: var(--ink); }
  .update i, .problem i, .failed i { background: var(--alarm); }
  .update .state, .problem .state, .failed .state { color: var(--alarm); font-weight: 600; }
  h3 {
    margin: 0.15rem 0 0;
    font-size: 1.05rem;
    font-weight: 650;
    overflow: hidden;
    text-overflow: ellipsis;
    white-space: nowrap;
  }
  .address { margin: 0; font-size: 0.85rem; color: var(--ink-soft); font-variant-numeric: tabular-nums; }
  .version { margin-left: 0.6rem; }
  .edit { flex: none; padding: 0.4rem; border-color: transparent; background: none; color: var(--ink-soft); line-height: 0; }
  .edit:hover { border-color: var(--line); color: var(--ink); }
  svg { width: 1.1rem; fill: none; stroke: currentColor; stroke-width: 1.7; stroke-linecap: round; stroke-linejoin: round; }
</style>
