<script lang="ts">
  import { onMount, tick } from "svelte";
  import { BoardFile, Service } from "../../bindings/derslik/internal/teacher";
  import Dialog from "../shared/Dialog.svelte";
  import { messageOf } from "../shared/errors";
  import {
    board, boardHeight, boardWidth, bounds, isColor, layoutText, lineHeight, moved, pen, pictureSources, placePicture, readBoardFile, render,
    resizeText, rotated, snapAngle, textFont, toBoard, writeBoardFile, type Item, type Picture, type Stroke, type Text, type Tool,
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
    { value: "text", name: "Yazı", icon: "M5 6V4h14v2M12 4v16M9 20h6" },
    { value: "move", name: "Taşı", icon: "M12 3v18M3 12h18M12 3l-2.5 2.5M12 3l2.5 2.5M12 21l-2.5-2.5M12 21l2.5-2.5M3 12l2.5-2.5M3 12l2.5 2.5M21 12l-2.5-2.5M21 12l-2.5 2.5" },
  ];

  let tool = $state<Tool>("pen");
  let color = $state(colors[0]!.value);
  let width = $state(widths[1]!.value);
  let version = $state(0); // bumped after every change to the board
  let selected = $state.raw<Item>();
  // Colours picked with "Başka renk", newest first, while the program is open.
  let ownColors = $state<string[]>([]);
  let colorPicker: HTMLInputElement;
  let error = $state("");

  // Font sizes on the board for the three widths.
  const textSizes: Record<number, number> = { 3: 32, 6: 48, 12: 72 };
  // The text being written: where, what, and the item it replaces.
  let editing = $state<{ x: number; y: number; size: number; color: string; text: string; angle: number; old?: Text }>();
  let editor = $state<HTMLTextAreaElement>();

  // The teacher's own view; students always get the whole board.
  const minZoom = 0.5;
  const maxZoom = 4;
  let zoom = $state(1);
  let stage: HTMLDivElement;

  let canvas: HTMLCanvasElement;
  let ctx: CanvasRenderingContext2D;
  let picker: HTMLInputElement;
  const images = new Map<string, HTMLImageElement>();

  // What the pointer is doing now; not part of the board until it ends.
  let live: Stroke | undefined;
  let drag: { from: Item; now: Item; x: number; y: number; mode: "move" | "resize" | "rotate" } | undefined;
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
  // An undo can take the selected item away.
  const box = $derived(selected && (dragging || view.items.includes(selected)) ? selected : undefined);
  const area = $derived(box && bounds(box));
  // Where the selected item ends up on screen, turned: the bar goes under it.
  const outer = $derived.by(() => {
    if (!area) return undefined;
    const t = box?.kind === "text" ? ((box.angle ?? 0) * Math.PI) / 180 : 0;
    const hw = Math.abs((area.w / 2) * Math.cos(t)) + Math.abs((area.h / 2) * Math.sin(t));
    const hh = Math.abs((area.w / 2) * Math.sin(t)) + Math.abs((area.h / 2) * Math.cos(t));
    const cx = area.x + area.w / 2;
    const cy = area.y + area.h / 2;
    return { left: Math.max(0, cx - hw), bottom: Math.min(boardHeight, cy + hh) };
  });

  // A short message under the board. Clearing asks nothing; for a few
  // seconds its message offers to take it back. Any other change ends the
  // message, so that undo only ever brings the page back.
  let toast = $state<{ text: string; undo?: () => void }>();
  let toastTimer: ReturnType<typeof setTimeout> | undefined;

  function changed() {
    version++;
    toast = undefined;
  }

  function say(text: string, undo?: () => void) {
    toast = { text, undo };
    clearTimeout(toastTimer);
    toastTimer = setTimeout(() => (toast = undefined), 6000);
  }

  function clearPage() {
    act(() => board.clear());
    say("Sayfa temizlendi", () => board.undo());
  }

  function removePage() {
    const hadItems = board.page.items.length > 0;
    const removed = board.removePage();
    changed();
    if (removed) say("Sayfa silindi", () => board.restorePage(removed));
    else if (hadItems) say("Sayfa temizlendi", () => board.undo());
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

  function picture(from: HTMLCanvasElement = canvas): Promise<string> {
    return new Promise((resolve, reject) => {
      from.toBlob((blob) => {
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
      clearTimeout(toastTimer);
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
    if (tool === "text") {
      e.preventDefault(); // the editor keeps the focus
      write(p.x, p.y);
      return;
    }
    canvas.setPointerCapture(e.pointerId);
    if (tool === "move") {
      const it = board.itemAt(p.x, p.y);
      selected = it;
      if (it) {
        drag = { from: it, now: it, x: p.x, y: p.y, mode: "move" };
        dragging = true;
      }
      return;
    }
    selected = undefined;
    live = { kind: "stroke", ...pen(tool, color, width), points: [p.x, p.y] };
    schedule();
  }

  function startHandle(e: PointerEvent, mode: "resize" | "rotate") {
    if (!box || e.button !== 0) return;
    e.stopPropagation();
    canvas.setPointerCapture(e.pointerId);
    const p = point(e);
    drag = { from: box, now: box, x: p.x, y: p.y, mode };
    dragging = true;
  }

  // Text at another size, measured with the board's own font.
  function sized(t: Text, size: number): Text {
    return resizeText(t, size, (line, s) => {
      ctx.font = textFont(s);
      return ctx.measureText(line).width;
    });
  }

  // A picture keeps its shape, text changes its font size.
  function scaled(it: Item, w: number): Item {
    if (it.kind === "picture") {
      w = Math.max(40, w);
      return { ...it, w, h: (w * it.h) / it.w };
    }
    if (it.kind === "text") return sized(it, (it.size * w) / Math.max(1, it.w));
    return it;
  }

  // Replaces the selected item, as one step to undo.
  function change(next: Item) {
    if (!box || next === box) return;
    board.replace(box, next);
    selected = next;
    changed();
  }

  function resizeKey(e: KeyboardEvent) {
    if (!box || (e.key !== "ArrowRight" && e.key !== "ArrowLeft")) return;
    e.preventDefault();
    if (box.kind !== "stroke") change(scaled(box, box.w * (e.key === "ArrowRight" ? 1.1 : 1 / 1.1)));
  }

  function rotateKey(e: KeyboardEvent) {
    if (box?.kind !== "text" || (e.key !== "ArrowRight" && e.key !== "ArrowLeft")) return;
    e.preventDefault();
    change(rotated(box, snapAngle((box.angle ?? 0) + (e.key === "ArrowRight" ? 15 : -15))));
  }

  function grow(factor: number) {
    if (box?.kind === "text") change(sized(box, box.size * factor));
  }

  // A swatch colours the selected text too.
  function pick(c: string) {
    color = c;
    if (box?.kind === "text") {
      if (box.color !== c) change({ ...box, color: c });
      return;
    }
    if (tool === "eraser" || tool === "move") tool = "pen";
  }

  function pickOwn() {
    const c = colorPicker.value.toLowerCase();
    if (!isColor(c)) return;
    ownColors = [c, ...ownColors.filter((o) => o !== c)].slice(0, 4);
    pick(c);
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
      const { from, x, y, mode } = drag;
      if (mode === "resize") {
        if (from.kind !== "stroke") drag.now = scaled(from, from.w + p.x - x);
      } else if (mode === "rotate" && from.kind === "text") {
        // The handle sits above the middle, so straight up is no turn.
        const cx = from.x + from.w / 2;
        const cy = from.y + from.h / 2;
        const a = (Math.atan2(p.y - cy, p.x - cx) * 180) / Math.PI + 90;
        drag.now = rotated(from, e.shiftKey ? snapAngle(a) : Math.round(a));
      } else {
        drag.now = moved(from, p.x - x, p.y - y);
      }
      selected = drag.now;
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
        selected = now;
      }
      changed();
    }
  }

  // Opens the editor: on the text under the point, or for new text there.
  async function write(x: number, y: number) {
    finishText();
    const it = board.itemAt(x, y);
    if (it?.kind === "text") {
      editing = { x: it.x, y: it.y, size: it.size, color: it.color, text: it.text, angle: it.angle ?? 0, old: it };
    } else {
      const size = textSizes[width] ?? 48;
      editing = { x, y: y - (size * lineHeight) / 2, size, color, text: "", angle: 0 };
    }
    selected = undefined;
    await tick();
    editor?.focus();
  }

  // Puts the written text on the board; empty text removes what it replaced.
  function finishText() {
    const e = editing;
    if (!e) return;
    editing = undefined;
    const text = e.text.replace(/\s+$/, "");
    if (!text) {
      if (e.old) act(() => board.remove(e.old!));
      return;
    }
    ctx.font = textFont(e.size);
    const item: Text = {
      kind: "text", x: e.x, y: e.y, text, color: e.color, size: e.size, ...layoutText(text, e.size, (l) => ctx.measureText(l).width),
      ...(e.angle ? { angle: e.angle } : {}),
    };
    if (e.old) {
      if (e.old.text !== text) act(() => board.replace(e.old!, item));
    } else act(() => board.add(item));
  }

  function editorKey(e: KeyboardEvent) {
    if (e.key === "Enter" && !e.shiftKey) {
      e.preventDefault();
      finishText();
    } else if (e.key === "Escape") {
      e.preventDefault();
      editing = undefined;
    }
  }

  // Zooms around a point of the window, by default the middle of the board.
  async function setZoom(next: number, cx?: number, cy?: number) {
    next = Math.min(maxZoom, Math.max(minZoom, next));
    if (next === zoom) return;
    finishText();
    const before = canvas.getBoundingClientRect();
    cx ??= before.left + before.width / 2;
    cy ??= before.top + before.height / 2;
    const fx = (cx - before.left) / before.width;
    const fy = (cy - before.top) / before.height;
    zoom = next;
    await tick();
    const after = canvas.getBoundingClientRect();
    stage.scrollLeft += after.left + fx * after.width - cx;
    stage.scrollTop += after.top + fy * after.height - cy;
  }

  // Ctrl and the wheel, or two fingers spread on a touchpad, zoom.
  function wheelZoom(node: HTMLElement) {
    const onWheel = (e: WheelEvent) => {
      if (!e.ctrlKey) return;
      e.preventDefault();
      setZoom(zoom * Math.exp(-e.deltaY / 500), e.clientX, e.clientY);
    };
    node.addEventListener("wheel", onWheel, { passive: false });
    return () => node.removeEventListener("wheel", onWheel);
  }

  async function saveBoard() {
    finishText();
    try {
      if (await Service.SaveBoard(writeBoardFile(board))) say("Tahta kaydedildi");
    } catch (e) {
      error = messageOf(e);
    }
  }

  async function savePicture() {
    finishText();
    try {
      if (await Service.SaveBoardPicture(await picture())) say("Sayfa resim olarak kaydedildi");
    } catch (e) {
      error = messageOf(e);
    }
  }

  // Every page as pictures in a folder, or all of them as one PDF. Each page is
  // drawn off screen as the board draws it, once its pictures are loaded, and
  // sent on its own so that a large board is never one message.
  let exporting = $state(false);

  async function exportBoard(kind: BoardFile) {
    finishText();
    exporting = true;
    try {
      const pages = board.pages.map((p) => [...p.items]);
      const found = await Service.StartBoardExport(kind, pages.length);
      if (!found.chosen) return;
      if (found.existing > 0 && !(await ask(found.existing))) {
        await Service.CancelBoardExport();
        return;
      }
      const off = document.createElement("canvas");
      off.width = boardWidth;
      off.height = boardHeight;
      const offCtx = off.getContext("2d")!;
      for (const [i, items] of pages.entries()) {
        await Promise.all(pictureSources(items).map(loaded));
        render(offCtx, items, images);
        await Service.AddBoardPage(i + 1, await picture(off));
      }
      const n = await Service.FinishBoardExport();
      say(kind === BoardFile.BoardFilePDF ? `${n} sayfalık PDF kaydedildi` : `${n} sayfa resim olarak kaydedildi`);
    } catch (e) {
      error = messageOf(e);
      void Service.CancelBoardExport();
    } finally {
      exporting = false;
    }
  }

  async function loaded(src: string): Promise<void> {
    let img = images.get(src);
    if (!img) {
      img = new Image();
      img.src = src;
      images.set(src, img);
    }
    await img.decode();
  }

  // Asks once before pictures already in the folder are written over.
  let question = $state<{ existing: number; answer: (yes: boolean) => void }>();

  function ask(existing: number): Promise<boolean> {
    return new Promise((resolve) => {
      question = {
        existing,
        answer: (yes) => {
          question = undefined;
          resolve(yes);
        },
      };
    });
  }

  async function openBoard() {
    finishText();
    try {
      const text = await Service.OpenBoard();
      if (!text) return;
      board.open(readBoardFile(text));
      selected = undefined;
      changed();
      error = "";
    } catch (e) {
      error = messageOf(e);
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
    if (e.target instanceof HTMLInputElement || e.target instanceof HTMLTextAreaElement) return;
    const ctrl = e.ctrlKey || e.metaKey;
    const key = e.key.toLowerCase();
    if (ctrl && (key === "+" || key === "=")) setZoom(zoom * 1.25);
    else if (ctrl && key === "-") setZoom(zoom / 1.25);
    else if (ctrl && key === "0") setZoom(1);
    else if (ctrl && key === "s") saveBoard();
    else if (ctrl && key === "o") openBoard();
    else if (ctrl && key === "z" && !e.shiftKey) act(() => board.undo());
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
          style:--c={c.value} onclick={() => pick(c.value)}>
        </button>
      {/each}
      {#each ownColors as c (c)}
        <button role="radio" aria-checked={color === c} aria-label="Seçilen renk {c}" title={c} class={["swatch", { on: color === c }]}
          style:--c={c} onclick={() => pick(c)}>
        </button>
      {/each}
      <label class="more" title="Başka renk">
        <svg viewBox="0 0 24 24" aria-hidden="true"><path d="M12 5v14M5 12h14" /></svg>
        <input bind:this={colorPicker} type="color" value={color.length === 7 ? color : "#000000"} onchange={pickOwn} aria-label="Başka renk" />
      </label>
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
    <button onclick={clearPage} disabled={view.items.length === 0}>Sayfayı temizle</button>

    <span class="gap"></span>
    {#if error}<p class="problem" role="alert">{error}</p>{/if}
    <button class={["share", { sharing }]} onclick={toggleSharing} disabled={!sharing && online === 0}
      title={online === 0 ? "Bağlı öğrenci yok" : ""}>
      {sharing ? "Paylaşımı bitir" : "Öğrencilere göster"}
    </button>
  </div>

  <div class="stage" bind:this={stage} {@attach wheelZoom}>
    <div class={["paper", tool, { sharing }]} style:--zoom={zoom}>
      <canvas bind:this={canvas} width={boardWidth} height={boardHeight} aria-label="Beyaz tahta, sayfa {view.page}"
        onpointerdown={down} onpointermove={move} onpointerup={up} onpointercancel={up}></canvas>
      {#if box && area && tool === "move"}
        <div class="selection"
          style:left="{(area.x / boardWidth) * 100}%" style:top="{(area.y / boardHeight) * 100}%"
          style:width="{(area.w / boardWidth) * 100}%" style:height="{(area.h / boardHeight) * 100}%"
          style:rotate="{box.kind === 'text' ? (box.angle ?? 0) : 0}deg">
          {#if box.kind !== "stroke"}
            <button class="handle" aria-label="{box.kind === 'text' ? 'Yazının' : 'Resmin'} boyutu: sağ ok büyütür, sol ok küçültür"
              title="Sürükleyerek boyutlandırın" onpointerdown={(e) => startHandle(e, "resize")} onkeydown={resizeKey}></button>
          {/if}
          {#if box.kind === "text"}
            <button class="turn" aria-label="Yazıyı döndür: sağ ok saat yönünde, sol ok ters yönde 15 derece"
              title="Sürükleyerek döndürün; Shift ile 15 derecelik adımlarla" onpointerdown={(e) => startHandle(e, "rotate")} onkeydown={rotateKey}></button>
          {/if}
        </div>
        <div class="selbar" role="group" aria-label="Seçilen"
          style:left="{((outer?.left ?? 0) / boardWidth) * 100}%" style:top="{((outer?.bottom ?? 0) / boardHeight) * 100}%">
          {#if box.kind === "text"}
            <button onclick={() => grow(1 / 1.2)} disabled={box.size <= 12} aria-label="Yazıyı küçült" title="Yazıyı küçült">A−</button>
            <button onclick={() => grow(1.2)} disabled={box.size >= 400} aria-label="Yazıyı büyüt" title="Yazıyı büyüt">A+</button>
            <button onclick={() => box?.kind === "text" && change(rotated(box, 0))} disabled={!box.angle}
              aria-label="Döndürmeyi sıfırla" title="Döndürmeyi sıfırla">0°</button>
          {/if}
          <button onclick={() => act(() => board.remove(box))}>Sil</button>
        </div>
      {/if}
      {#if editing}
        <textarea bind:this={editor} bind:value={editing.text} class="editor" aria-label="Tahtaya yazı"
          rows={Math.max(1, editing.text.split("\n").length)}
          style:left="{(editing.x / boardWidth) * 100}%" style:top="{(editing.y / boardHeight) * 100}%"
          style:--size={editing.size / boardWidth} style:color={editing.color} style:rotate="{editing.angle}deg"
          onkeydown={editorKey} onblur={finishText}></textarea>
      {/if}
      {#if sharing}<p class="on-air">Öğrenciler bu sayfayı görüyor</p>{/if}
    </div>
  </div>
  <div class="foot">
    {#if toast}
      <p class="toast" role="status">
        {toast.text}
        {#if toast.undo}<button onclick={() => act(toast!.undo!)}>Geri al</button>{/if}
      </p>
    {/if}

    <nav class="pages" aria-label="Sayfalar">
      <button onclick={() => act(() => board.go(-1))} disabled={view.atStart} aria-label="Önceki sayfa">
        <svg viewBox="0 0 24 24" aria-hidden="true"><path d="M15 5l-7 7 7 7" /></svg>
      </button>
      <span>Sayfa {view.page}</span>
      <button onclick={() => act(() => board.go(1))} disabled={view.atEnd} aria-label="Sonraki sayfa">
        <svg viewBox="0 0 24 24" aria-hidden="true"><path d="M9 5l7 7-7 7" /></svg>
      </button>
      <button onclick={() => act(() => board.addPage())}>Sayfa ekle</button>
      <button onclick={removePage}>Sayfayı sil</button>
      <span class="sep"></span>
      <button onclick={saveBoard} title="Bütün sayfaları kaydeder (Ctrl+S)">Tahtayı kaydet</button>
      <button onclick={openBoard} title="Kaydedilmiş bir tahtayı açar (Ctrl+O)">Tahta aç</button>
      <button onclick={savePicture} title="Bu sayfayı PNG resmi olarak kaydeder">Resim olarak kaydet</button>
      <button onclick={() => exportBoard(BoardFile.BoardFilePictures)} disabled={exporting}
        title="Her sayfayı seçilen klasöre ayrı bir PNG resmi olarak kaydeder">Tümünü resim olarak kaydet</button>
      <button onclick={() => exportBoard(BoardFile.BoardFilePDF)} disabled={exporting}
        title="Bütün sayfaları tek bir PDF belgesine kaydeder">PDF olarak kaydet</button>
      <span class="sep"></span>
      <div class="zoom" role="group" aria-label="Yakınlaştırma">
        <button onclick={() => setZoom(zoom / 1.25)} disabled={zoom <= minZoom} aria-label="Uzaklaştır" title="Uzaklaştır (Ctrl+−)">−</button>
        <button class="level" onclick={() => setZoom(1)} title="Sığdır (Ctrl+0)">%{Math.round(zoom * 100)}</button>
        <button onclick={() => setZoom(zoom * 1.25)} disabled={zoom >= maxZoom} aria-label="Yakınlaştır" title="Yakınlaştır (Ctrl++)">+</button>
      </div>
    </nav>
  </div>
</div>

{#if question}
  <Dialog title="Aynı adda dosyalar var" onclose={() => question?.answer(false)}>
    <p class="ask">Bu klasörde aynı adda {question.existing} dosya zaten var. Üzerlerine yazılsın mı?</p>
    <div class="answers">
      <button data-start onclick={() => question?.answer(false)}>Vazgeç</button>
      <button class="primary" onclick={() => question?.answer(true)}>Üzerine yaz</button>
    </div>
  </Dialog>
{/if}

<style>
  .foot { position: relative; }
  .ask { margin: 0.75rem 0 1.25rem; }
  .answers { display: flex; justify-content: flex-end; gap: 0.5rem; }
  .board-view { position: relative; height: 100%; display: flex; flex-direction: column; background: #dfe5e0; }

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

  .stage { position: relative; flex: 1; min-height: 0; padding: 2.25rem 1rem 1rem; display: grid; overflow: auto; container-type: size; }
  .paper {
    position: relative;
    margin: auto; /* centred, yet all of it can be scrolled to when zoomed */
    width: calc(min(100cqw, 100cqh * 16 / 9) * var(--zoom));
    container-type: inline-size; /* the editor's font follows the paper */
    aspect-ratio: 16 / 9;
    box-shadow: 0 1px 4px rgb(24 35 31 / 0.25);
    outline: 4px solid transparent;
  }
  .paper.sharing { outline-color: var(--chalk); }
  canvas { display: block; width: 100%; height: 100%; background: #fff; touch-action: none; cursor: crosshair; }
  .move canvas { cursor: default; }
  .text canvas { cursor: text; }
  .editor {
    position: absolute;
    min-width: 4em;
    margin: 0;
    padding: 0;
    border: 1px dashed var(--board);
    background: rgb(255 255 255 / 0.85);
    font: 600 calc(var(--size) * 100cqw) / 1.25 "Segoe UI", system-ui, sans-serif;
    field-sizing: content;
    resize: none;
    overflow: hidden;
    white-space: pre;
  }
  .selection { position: absolute; outline: 2px dashed var(--board); outline-offset: 3px; pointer-events: none; }
  .turn {
    position: absolute;
    padding: 0;
    left: calc(50% - 9px);
    top: -36px;
    width: 18px;
    height: 18px;
    border: 2px solid #fff;
    border-radius: 50%;
    background: var(--board);
    cursor: grab;
    pointer-events: auto;
  }
  .turn::after { content: ""; position: absolute; left: 6px; top: 16px; width: 2px; height: 14px; background: var(--board); }
  .selbar {
    position: absolute;
    z-index: 1;
    display: flex;
    gap: 0.25rem;
    margin-top: 14px;
    padding: 0.25rem;
    border-radius: 6px;
    background: var(--board-deep);
    box-shadow: 0 2px 8px rgb(24 35 31 / 0.3);
  }
  .selbar button { padding: 0.2rem 0.6rem; border-color: rgb(255 255 255 / 0.35); background: transparent; color: #fff; font-weight: 650; white-space: nowrap; }
  .selbar button:hover:not(:disabled) { border-color: #fff; }
  .more {
    position: relative;
    display: grid;
    place-items: center;
    width: 1.9rem;
    height: 1.9rem;
    border-radius: 50%;
    border: 2px dashed rgb(255 255 255 / 0.6);
    cursor: pointer;
  }
  .more:hover, .more:focus-within { border-color: #fff; }
  .more input { position: absolute; inset: 0; width: 100%; height: 100%; opacity: 0; cursor: pointer; }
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

  .toast {
    position: absolute;
    left: 50%;
    bottom: calc(100% + 0.75rem);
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
  .toast button { padding: 0.25rem 0.7rem; background: #fff; color: var(--board-deep); border-color: #fff; font-weight: 650; }

  .pages { display: flex; flex-wrap: wrap; justify-content: center; align-items: center; gap: 0.5rem; padding: 0.5rem; }
  .pages button { white-space: nowrap; }
  .pages span { min-width: 6.5rem; text-align: center; font-variant-numeric: tabular-nums; font-weight: 600; }
  .pages .sep { min-width: 0; width: 1px; height: 1.5rem; background: rgb(24 35 31 / 0.2); }
  .zoom { display: flex; gap: 0.2rem; }
  .zoom .level { min-width: 4.2rem; justify-content: center; font-variant-numeric: tabular-nums; }
  .pages button { display: flex; align-items: center; padding: 0.35rem 0.7rem; }
  .pages svg { width: 1.1rem; height: 1.1rem; fill: none; stroke: currentColor; stroke-width: 2; stroke-linecap: round; stroke-linejoin: round; }
</style>
