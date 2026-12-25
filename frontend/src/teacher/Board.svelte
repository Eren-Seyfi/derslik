<script lang="ts">
  import { onMount } from "svelte";
  import { Service } from "../../bindings/derslik/internal/teacher";
  import { messageOf } from "../shared/errors";
  import {
    board, boardHeight, boardWidth, moved, pen, placePicture, render, toBoard,
    type Item, type Picture, type Stroke, type Tool,
  } from "./board";

  let { sharing, online, onclose }: { sharing: boolean; online: number; onclose: () => void } = $props();

  const colors = [
    { value: "#1d2420", name: "Siyah" },
    { value: "#1f5fbf", name: "Mavi" },
    { value: "#c62828", name: "Kırmızı" },
    { value: "#2e7d32", name: "Yeşil" },
    { value: "#e07b00", name: "Turuncu" },
    { value: "#6a3ea1", name: "Mor" },
  ];
  const widths = [
    { value: 3, name: "İnce" },
    { value: 6, name: "Orta" },
    { value: 12, name: "Kalın" },
  ];
  const tools: { value: Tool; name: string; icon: string }[] = [
    { value: "pen", name: "Kalem", icon: "M4 20l1-4L16 5l3 3L8 19l-4 1ZM14 7l3 3" },
    { value: "marker", name: "Fosforlu kalem", icon: "M6 20h6M9 16l-3-3 8-8 3 3-8 8Zm-3-3-1 4 3-1" },
    { value: "eraser", name: "Silgi", icon: "M8 19h11M5 15l8-8 5 5-7 7H9Z" },
    { value: "move", name: "Taşı", icon: "M12 3v18M3 12h18M12 3l-2.5 2.5M12 3l2.5 2.5M12 21l-2.5-2.5M12 21l2.5-2.5M3 12l2.5-2.5M3 12l2.5 2.5M21 12l-2.5-2.5M21 12l-2.5 2.5" },
  ];

  let tool = $state<Tool>("pen");
  let color = $state(colors[0]!.value);
  let width = $state(widths[1]!.value);
  let version = $state(0); // bumped after every change to the board
  let selected = $state.raw<Picture>();
  let error = $state("");

  let canvas: HTMLCanvasElement;
  let ctx: CanvasRenderingContext2D;
  let picker: HTMLInputElement;
  const images = new Map<string, HTMLImageElement>();

  // What the pointer is doing now; not part of the board until it ends.
  let live: Stroke | undefined;
  let drag: { from: Item; now: Item; x: number; y: number; resize: boolean } | undefined;
  let frame = 0;

  let dragging = $state(false);

  // The board is plain data; version tells when to read it again.
  const view = $derived.by(() => {
    void version;
    return {
      items: board.page.items,
      page: `${board.index + 1} / ${board.pages.length}`,
      canUndo: board.canUndo,
      canRedo: board.canRedo,
      atStart: board.index === 0,
      atEnd: board.index === board.pages.length - 1,
    };
  });
  // An undo can take the selected picture away.
  const box = $derived(selected && (dragging || view.items.includes(selected)) ? selected : undefined);

  // Clearing asks nothing; for a few seconds it offers to take it back. Any
  // other change ends the offer, so its undo only ever brings the page back.
  let cleared = $state(false);
  let clearedTimer: ReturnType<typeof setTimeout> | undefined;

  function changed() {
    version++;
    cleared = false;
  }

  function clearPage() {
    act(() => board.clear());
    cleared = true;
    clearTimeout(clearedTimer);
    clearedTimer = setTimeout(() => (cleared = false), 6000);
  }

  function items(): readonly Item[] {
    const list = board.page.items;
    return drag ? list.map((it) => (it === drag!.from ? drag!.now : it)) : list;
  }

  function redraw() {
    frame = 0;
    for (const it of board.page.items) {
      if (it.kind === "picture" && !images.has(it.src)) {
        const img = new Image();
        img.onload = () => schedule();
        img.src = it.src;
        images.set(it.src, img);
      }
    }
    render(ctx, items(), images, live);
    if (sharing) share();
  }

  function schedule() {
    if (!frame) frame = requestAnimationFrame(redraw);
  }

  // Students get the board at most eight times a second, and always its last state.
  let sending = false;
  let again = false;
  async function share() {
    if (sending) {
      again = true;
      return;
    }
    sending = true;
    do {
      again = false;
      const started = performance.now();
      try {
        await Service.SetBoard(await picture());
        error = "";
      } catch (e) {
        error = messageOf(e);
      }
      const rest = 125 - (performance.now() - started);
      if (rest > 0) await new Promise((r) => setTimeout(r, rest));
    } while (again && sharing);
    sending = false;
  }

  function picture(): Promise<string> {
    return new Promise((resolve, reject) => {
      canvas.toBlob((blob) => {
        if (!blob) return reject(new Error("Tahta resme dönüştürülemedi."));
        const reader = new FileReader();
        reader.onload = () => resolve(String(reader.result).slice(String(reader.result).indexOf(",") + 1));
        reader.onerror = () => reject(new Error("Tahta resme dönüştürülemedi."));
        reader.readAsDataURL(blob);
      }, "image/png");
    });
  }

  onMount(() => {
    ctx = canvas.getContext("2d")!;
    redraw();
    return () => {
      cancelAnimationFrame(frame);
      clearTimeout(clearedTimer);
    };
  });

  // Every change of the board, and the start of sharing, draws it again.
  $effect(() => {
    void version;
    void sharing;
    schedule();
  });

  function point(e: PointerEvent) {
    return toBoard(canvas.getBoundingClientRect(), e.clientX, e.clientY);
  }

  function down(e: PointerEvent) {
    if (e.button !== 0) return;
    const p = point(e);
    canvas.setPointerCapture(e.pointerId);
    if (tool === "move") {
      const it = board.itemAt(p.x, p.y);
      selected = it?.kind === "picture" ? it : undefined;
      if (it) {
        drag = { from: it, now: it, x: p.x, y: p.y, resize: false };
        dragging = true;
      }
      return;
    }
    selected = undefined;
    live = { kind: "stroke", ...pen(tool, color, width), points: [p.x, p.y] };
    schedule();
  }

  function startResize(e: PointerEvent) {
    if (!box || e.button !== 0) return;
    e.stopPropagation();
    canvas.setPointerCapture(e.pointerId);
    const p = point(e);
    drag = { from: box, now: box, x: p.x, y: p.y, resize: true };
    dragging = true;
  }

  function resizeKey(e: KeyboardEvent) {
    if (!box || (e.key !== "ArrowRight" && e.key !== "ArrowLeft")) return;
    e.preventDefault();
    const w = Math.max(40, box.w * (e.key === "ArrowRight" ? 1.1 : 1 / 1.1));
    const next = { ...box, w, h: (w * box.h) / box.w };
    board.replace(box, next);
    selected = next;
    changed();
  }

  function move(e: PointerEvent) {
    const p = point(e);
    if (live) {
      const pts = live.points;
      const dx = p.x - pts[pts.length - 2]!;
      const dy = p.y - pts[pts.length - 1]!;
      if (dx * dx + dy * dy < 2) return;
      pts.push(p.x, p.y);
      schedule();
    } else if (drag) {
      const { from, x, y, resize } = drag;
      if (resize && from.kind === "picture") {
        const w = Math.max(40, from.w + p.x - x);
        drag.now = { ...from, w, h: (w * from.h) / from.w };
      } else {
        drag.now = moved(from, p.x - x, p.y - y);
      }
      if (drag.now.kind === "picture") selected = drag.now;
      schedule();
    }
  }

  function up() {
    if (live) {
      board.add(live);
      live = undefined;
      changed();
    } else if (drag) {
      const { from, now } = drag;
      drag = undefined;
      dragging = false;
      if (now !== from) {
        board.replace(from, now);
        if (now.kind === "picture") selected = now;
      }
      changed();
    }
  }

  function act(f: () => void) {
    f();
    changed();
  }

  async function insert(event: Event) {
    const file = (event.currentTarget as HTMLInputElement).files?.[0];
    picker.value = "";
    if (!file) return;
    try {
      const src = await fitted(file);
      const img = new Image();
      img.src = src;
      await img.decode();
      images.set(src, img);
      const pic: Picture = { kind: "picture", src, ...placePicture(img.naturalWidth, img.naturalHeight) };
      board.add(pic);
      tool = "move";
      selected = pic;
      changed();
    } catch {
      error = "Bu resim açılamadı.";
    }
  }

  // A photograph is made no larger than the board, so pages stay light.
  async function fitted(file: File): Promise<string> {
    const bitmap = await createImageBitmap(file);
    const scale = Math.min(1, boardWidth / bitmap.width, boardHeight / bitmap.height);
    const c = document.createElement("canvas");
    c.width = Math.round(bitmap.width * scale);
    c.height = Math.round(bitmap.height * scale);
    c.getContext("2d")!.drawImage(bitmap, 0, 0, c.width, c.height);
    bitmap.close();
    return file.type === "image/jpeg" ? c.toDataURL("image/jpeg", 0.92) : c.toDataURL("image/png");
  }

  async function toggleSharing() {
    try {
      await (sharing ? Service.StopBroadcast() : Service.ShowBoard());
    } catch (e) {
      error = messageOf(e);
    }
  }

  function keys(e: KeyboardEvent) {
    if (e.target instanceof HTMLInputElement) return;
    const ctrl = e.ctrlKey || e.metaKey;
    const key = e.key.toLowerCase();
    if (ctrl && key === "z" && !e.shiftKey) act(() => board.undo());
    else if (ctrl && (key === "y" || (key === "z" && e.shiftKey))) act(() => board.redo());
    else if ((e.key === "Delete" || e.key === "Backspace") && box) act(() => board.remove(box));
    else if (e.key === "PageDown") act(() => board.go(1));
    else if (e.key === "PageUp") act(() => board.go(-1));
    else return;
    e.preventDefault();
  }
</script>

<svelte:window onkeydown={keys} />

<div class="board-view">
  <div class="toolbar" role="toolbar" aria-label="Tahta araçları">
    <button class="back" onclick={onclose}>
      <svg viewBox="0 0 24 24" aria-hidden="true"><path d="M15 5l-7 7 7 7" /></svg>
      Sınıf
    </button>

    <div class="group" role="radiogroup" aria-label="Araç">
      {#each tools as t (t.value)}
        <button role="radio" aria-checked={tool === t.value} aria-label={t.name} title={t.name} class={{ on: tool === t.value }}
          onclick={() => (tool = t.value)}>
          <svg viewBox="0 0 24 24" aria-hidden="true"><path d={t.icon} /></svg>
        </button>
      {/each}
    </div>

    <div class="group" role="radiogroup" aria-label="Renk">
      {#each colors as c (c.value)}
        <button role="radio" aria-checked={color === c.value} aria-label={c.name} title={c.name} class={["swatch", { on: color === c.value }]}
          style:--c={c.value} onclick={() => { color = c.value; if (tool === "eraser" || tool === "move") tool = "pen"; }}>
        </button>
      {/each}
    </div>

    <div class="group" role="radiogroup" aria-label="Kalınlık">
      {#each widths as w (w.value)}
        <button role="radio" aria-checked={width === w.value} aria-label={w.name} title={w.name} class={["width", { on: width === w.value }]}
          onclick={() => (width = w.value)}>
          <i style:--w="{w.value + 2}px"></i>
        </button>
      {/each}
    </div>

    <button onclick={() => picker.click()} title="Resim ekle">
      <svg viewBox="0 0 24 24" aria-hidden="true"><rect x="3.5" y="5" width="17" height="14" rx="1.5" /><path d="m3.5 16 5-5 4 4 3-3 5 5" /><circle cx="15.5" cy="9" r="1.5" /></svg>
      Resim ekle
    </button>
    <input bind:this={picker} type="file" accept="image/png,image/jpeg,image/gif,image/webp,image/bmp" onchange={insert} hidden />

    <div class="group">
      <button onclick={() => act(() => board.undo())} disabled={!view.canUndo} aria-label="Geri al" title="Geri al (Ctrl+Z)">
        <svg viewBox="0 0 24 24" aria-hidden="true"><path d="M9 7H5V3M5.5 7A8 8 0 1 1 4 13" /></svg>
      </button>
      <button onclick={() => act(() => board.redo())} disabled={!view.canRedo} aria-label="Yinele" title="Yinele (Ctrl+Y)">
        <svg viewBox="0 0 24 24" aria-hidden="true"><path d="M15 7h4V3M18.5 7A8 8 0 1 0 20 13" /></svg>
      </button>
    </div>
    {#if box}
      <button onclick={() => act(() => board.remove(box))}>Resmi sil</button>
    {/if}
    <button onclick={clearPage} disabled={view.items.length === 0}>Sayfayı temizle</button>

    <span class="gap"></span>
    {#if error}<p class="problem" role="alert">{error}</p>{/if}
    <button class={["share", { sharing }]} onclick={toggleSharing} disabled={!sharing && online === 0}
      title={online === 0 ? "Bağlı öğrenci yok" : ""}>
      {sharing ? "Paylaşımı bitir" : "Öğrencilere göster"}
    </button>
  </div>

  <div class="stage">
    <div class={["paper", tool, { sharing }]}>
      <canvas bind:this={canvas} width={boardWidth} height={boardHeight} aria-label="Beyaz tahta, sayfa {view.page}"
        onpointerdown={down} onpointermove={move} onpointerup={up} onpointercancel={up}></canvas>
      {#if box && tool === "move"}
        <div class="selection"
          style:left="{(box.x / boardWidth) * 100}%" style:top="{(box.y / boardHeight) * 100}%"
          style:width="{(box.w / boardWidth) * 100}%" style:height="{(box.h / boardHeight) * 100}%">
          <button class="handle" aria-label="Resmin boyutu: sağ ok büyütür, sol ok küçültür" title="Sürükleyerek boyutlandırın"
            onpointerdown={startResize} onkeydown={resizeKey}></button>
        </div>
      {/if}
      {#if sharing}<p class="on-air">Öğrenciler bu sayfayı görüyor</p>{/if}
      {#if cleared}
        <p class="cleared" role="status">
          Sayfa temizlendi
          <button onclick={() => act(() => board.undo())}>Geri al</button>
        </p>
      {/if}
    </div>
  </div>

  <nav class="pages" aria-label="Sayfalar">
    <button onclick={() => act(() => board.go(-1))} disabled={view.atStart} aria-label="Önceki sayfa">
      <svg viewBox="0 0 24 24" aria-hidden="true"><path d="M15 5l-7 7 7 7" /></svg>
    </button>
    <span>Sayfa {view.page}</span>
    <button onclick={() => act(() => board.go(1))} disabled={view.atEnd} aria-label="Sonraki sayfa">
      <svg viewBox="0 0 24 24" aria-hidden="true"><path d="M9 5l7 7-7 7" /></svg>
    </button>
    <button onclick={() => act(() => board.addPage())}>Sayfa ekle</button>
    <button onclick={() => act(() => board.removePage())}>Sayfayı sil</button>
  </nav>
</div>

<style>
  .board-view { height: 100%; display: flex; flex-direction: column; background: #dfe5e0; }

  .toolbar {
    display: flex;
    flex-wrap: wrap;
    align-items: center;
    gap: 0.5rem;
    padding: 0.5rem 1rem;
    background: var(--board);
    color: #fff;
  }
  .toolbar button {
    display: flex;
    align-items: center;
    gap: 0.35rem;
    padding: 0.35rem 0.6rem;
    border-color: rgb(255 255 255 / 0.35);
    background: transparent;
    color: #fff;
  }
  .toolbar button:hover:not(:disabled) { border-color: #fff; }
  .toolbar button.on { background: #fff; color: var(--board-deep); border-color: #fff; }
  .toolbar svg { width: 1.2rem; height: 1.2rem; fill: none; stroke: currentColor; stroke-width: 1.8; stroke-linecap: round; stroke-linejoin: round; }
  .back { font-weight: 650; }
  .group { display: flex; gap: 0.2rem; padding: 0 0.4rem; border-left: 1px solid rgb(255 255 255 / 0.2); }
  .toolbar .swatch { width: 1.9rem; height: 1.9rem; padding: 0; border-radius: 50%; background: var(--c); border: 2px solid rgb(255 255 255 / 0.5); }
  .toolbar .swatch.on { background: var(--c); border-color: var(--chalk); box-shadow: 0 0 0 2px var(--board-deep) inset; }
  .toolbar .width { width: 2rem; height: 2rem; justify-content: center; padding: 0; }
  .width i { width: var(--w); height: var(--w); border-radius: 50%; background: currentColor; }
  .gap { flex: 1; }
  .problem { color: #ffd3cd; font-weight: 600; font-size: 0.9rem; }
  .toolbar .share { background: #fff; color: var(--board-deep); border-color: #fff; font-weight: 650; }
  .toolbar .share.sharing { background: var(--chalk); border-color: var(--chalk); color: var(--ink); }

  .stage { flex: 1; min-height: 0; padding: 2.25rem 1rem 1rem; display: grid; place-items: center; container-type: size; }
  .paper {
    position: relative;
    width: min(100cqw, 100cqh * 16 / 9);
    aspect-ratio: 16 / 9;
    box-shadow: 0 1px 4px rgb(24 35 31 / 0.25);
    outline: 4px solid transparent;
  }
  .paper.sharing { outline-color: var(--chalk); }
  canvas { display: block; width: 100%; height: 100%; background: #fff; touch-action: none; cursor: crosshair; }
  .move canvas { cursor: default; }
  .selection { position: absolute; outline: 2px dashed var(--board); pointer-events: none; }
  .handle {
    position: absolute;
    padding: 0;
    right: -9px;
    bottom: -9px;
    width: 18px;
    height: 18px;
    border: 2px solid #fff;
    border-radius: 3px;
    background: var(--board);
    cursor: nwse-resize;
    pointer-events: auto;
  }
  .on-air {
    position: absolute;
    top: -1.9rem;
    left: 0;
    padding: 0.1rem 0.6rem;
    border-radius: 4px 4px 0 0;
    background: var(--chalk);
    color: var(--ink);
    font-size: 0.85rem;
    font-weight: 650;
  }

  .cleared {
    position: absolute;
    left: 50%;
    bottom: 1rem;
    translate: -50% 0;
    display: flex;
    align-items: center;
    gap: 0.75rem;
    padding: 0.4rem 0.5rem 0.4rem 0.9rem;
    border-radius: 6px;
    background: var(--board-deep);
    color: #fff;
    font-weight: 600;
    box-shadow: 0 2px 8px rgb(24 35 31 / 0.3);
  }
  .cleared button { padding: 0.25rem 0.7rem; background: #fff; color: var(--board-deep); border-color: #fff; font-weight: 650; }

  .pages { display: flex; justify-content: center; align-items: center; gap: 0.5rem; padding: 0.5rem; }
  .pages span { min-width: 6.5rem; text-align: center; font-variant-numeric: tabular-nums; font-weight: 600; }
  .pages button { display: flex; align-items: center; padding: 0.35rem 0.7rem; }
  .pages svg { width: 1.1rem; height: 1.1rem; fill: none; stroke: currentColor; stroke-width: 2; stroke-linecap: round; stroke-linejoin: round; }
</style>
