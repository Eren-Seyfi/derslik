<script lang="ts">
  import { tick } from "svelte";
  import type { DeviceView } from "../../bindings/derslik/internal/teacher";

  let { device, picture, onenlarge, onrename, onremove, onmove }: {
    device: DeviceView;
    picture: number;
    onenlarge: () => void;
    onrename: (name: string) => Promise<boolean>;
    onremove: () => void;
    onmove: (step: number) => void;
  } = $props();

  const texts: Record<string, string> = {
    offline: "Bağlı değil",
    online: "Bağlı",
    starting: "Ekran bekleniyor",
    watching: "İzleniyor",
    update: "Güncelleme gerekli",
    problem: "Görüntü alınamıyor, yeniden denenecek",
  };

  let editing = $state(false);
  let name = $state("");
  let field = $state<HTMLInputElement>();

  const live = $derived(device.status === "watching" && picture > 0);

  async function edit() {
    name = device.name;
    editing = true;
    await tick();
    field?.select();
  }

  async function finish(save: boolean) {
    if (!editing) return;
    editing = false;
    if (save && name.trim() !== "" && name.trim() !== device.name) await onrename(name);
  }

  function keys(event: KeyboardEvent) {
    if (!event.altKey || (event.key !== "ArrowLeft" && event.key !== "ArrowRight")) return;
    event.preventDefault();
    onmove(event.key === "ArrowLeft" ? -1 : 1);
  }
</script>

<article class={device.status}>
  {#if live}
    <button class="screen" onclick={onenlarge} title="Büyüt" aria-label={`${device.name} ekranını büyüt`}>
      <img src={`/frames/${device.id}?s=${picture}`} alt="" draggable="false" />
    </button>
  {:else}
    <div class="screen"><span>{texts[device.status]}</span></div>
  {/if}
  <footer>
    {#if editing}
      <input bind:value={name} bind:this={field} maxlength="64" aria-label="Cihaz adı"
        onblur={() => finish(true)}
        onkeydown={(e) => {
          if (e.key === "Enter") void finish(true);
          if (e.key === "Escape") void finish(false);
        }} />
    {:else}
      <button class="name" onclick={edit} onkeydown={keys}
        title={`${device.hostname}. Adı değiştirmek için tıklayın, sırayı değiştirmek için sürükleyin veya Alt ile ok tuşlarını kullanın.`}>
        {device.name}
      </button>
      <button class="remove" onclick={onremove} aria-label={`${device.name} cihazını sil`} title="Cihazı sil">
        <svg viewBox="0 0 16 16" aria-hidden="true"><path d="m4 4 8 8M12 4l-8 8" /></svg>
      </button>
    {/if}
  </footer>
</article>

<style>
  .screen {
    width: 100%;
    padding: 0;
    aspect-ratio: 16 / 9;
    display: grid;
    place-items: center;
    overflow: hidden;
    border: 3px solid var(--screen);
    border-radius: 6px;
    background: var(--screen);
    color: #dfe6e1;
    text-align: center;
  }
  .watching .screen { border-color: var(--chalk); }
  button.screen:hover { border-color: var(--board); }
  .offline .screen { border-color: var(--line); background: #e3e8e4; color: var(--ink-soft); }
  .update .screen, .problem .screen { border-color: var(--alarm); }
  .screen span { padding: 0 0.75rem; }
  img { width: 100%; height: 100%; object-fit: contain; display: block; }

  footer { display: flex; align-items: center; gap: 0.25rem; margin-top: 0.3rem; min-height: 2rem; }
  input { width: 100%; padding: 0.15rem 0.4rem; }
  .name {
    flex: 1;
    min-width: 0;
    padding: 0.15rem 0.3rem;
    border-color: transparent;
    background: none;
    text-align: left;
    font-weight: 600;
    overflow: hidden;
    text-overflow: ellipsis;
    white-space: nowrap;
  }
  .remove { padding: 0.3rem; border-color: transparent; background: none; color: var(--ink-soft); line-height: 0; }
  svg { width: 1rem; fill: none; stroke: currentColor; stroke-width: 1.6; stroke-linecap: round; }
</style>
