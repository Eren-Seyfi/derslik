<script lang="ts">
  import { onMount } from "svelte";
  import { Control, Service, type DeviceView } from "../../bindings/derslik/internal/teacher";
  import { messageOf } from "../shared/errors";
  import { Painter } from "../shared/painter";
  import type { Classroom } from "./classroom.svelte";
  import { inputEvent, InputQueue } from "./inputQueue";
  import { pictureArea, toRatio, Wheel } from "./pointer";

  let { room, device, control, presenting, presentPending, presentFailed }: {
    room: Classroom;
    device: DeviceView;
    control: Control;
    presenting: string; // the student shown to the class, if any
    presentPending: boolean;
    presentFailed: boolean;
  } = $props();

  const shownHere = $derived(presenting === device.id);

  let stage: HTMLElement;
  let canvas: HTMLCanvasElement;
  let drawn = $state(0);
  let busy = $state(false);

  const controlling = $derived(control === Control.ControlOn);
  const live = $derived(device.status === "watching");
  const status = $derived(
    shownHere && presentPending
      ? "Öğrencinin ekranında uyarı bekleniyor…"
      : presentFailed && !presenting
        ? "Öğrencinin ekranında uyarı çıkmadı, ekran sınıfa gösterilmedi."
        : controlling
      ? "Fare ve klavyeniz bu bilgisayarı kontrol ediyor. Bırakmak için Ctrl+Shift+F12."
      : control === Control.ControlStarting
        ? "Kontrol isteniyor…"
        : control === Control.ControlFailed
          ? "Kontrol sona erdi veya açılamadı. Yeniden deneyebilirsiniz."
          : live
            ? shownHere ? "Ekran sınıfa gösteriliyor." : "Ekran izleniyor."
            : device.status === "offline"
              ? "Bağlantı koptu. Bilgisayar geri gelince görüntü sürer."
              : "Görüntü bekleniyor…",
  );

  const painter = new Painter(
    () => canvas,
    () => room.pictures[device.id] ?? 0,
    (seq) => `/frames/${device.id}?s=${seq}`,
    (seq) => (drawn = seq),
  );

  $effect(() => {
    if (room.pictures[device.id]) void painter.draw();
  });

  // Input leaves this window only while the student side has confirmed control.
  let queue: InputQueue | undefined;
  let buttons = 0;
  let wheel = new Wheel();

  $effect(() => {
    if (!controlling) return;
    const q = new InputQueue(
      (events) => Service.SendInput(events),
      async (e) => {
        // If control has just ended on the other side, the status says so.
        await room.refresh();
        if (queue === q) room.error = messageOf(e);
      },
    );
    queue = q;
    buttons = 0;
    wheel = new Wheel();
    stage.focus();
    const alive = setInterval(() => q.ping(), 1000);
    return () => {
      clearInterval(alive);
      q.close();
      queue = undefined;
    };
  });

  function position(event: PointerEvent | WheelEvent, dragging = buttons !== 0) {
    return toRatio(event.clientX, event.clientY, pictureArea(canvas.getBoundingClientRect(), canvas.width, canvas.height), dragging);
  }

  function pointer(event: PointerEvent) {
    if (!queue) return;
    const at = position(event);
    if (at) queue.push(inputEvent("move", at));
    // While one button is held, further ones arrive as pointermove.
    const order = [1, 4, 2, 8, 16]; // bits of left, middle, right, back, forward
    for (const [button, bit] of order.entries()) {
      const down = (event.buttons & bit) !== 0;
      const was = (buttons & bit) !== 0;
      if (down === was || (down && !at)) continue;
      buttons ^= bit;
      queue.push(inputEvent("button", { button, down }));
    }
    if (event.type === "pointerdown") {
      event.preventDefault();
      stage.focus();
      stage.setPointerCapture(event.pointerId); // the release must arrive even outside
    }
  }

  function scroll(event: WheelEvent) {
    if (!queue) return;
    event.preventDefault();
    const at = position(event);
    if (!at) return;
    const steps = wheel.add(event);
    if (!steps) return;
    queue.push(inputEvent("move", at));
    queue.push(inputEvent("wheel", steps));
  }

  // Scrolling must be cancelled, which passive listeners cannot do.
  function wheelListener(node: HTMLElement) {
    node.addEventListener("wheel", scroll, { passive: false });
    return () => node.removeEventListener("wheel", scroll);
  }

  function key(event: KeyboardEvent) {
    if (!queue) {
      if (event.type === "keydown" && event.key === "Escape") void close();
      return;
    }
    if (event.target !== stage) return; // the buttons above stay usable
    event.preventDefault();
    if (event.code === "F12" && event.ctrlKey && event.shiftKey) {
      if (event.type === "keydown") void toggleControl();
      return;
    }
    queue.push(inputEvent("key", { code: event.code, down: event.type === "keydown" }));
  }

  // The release of a key pressed here goes to whichever window is next.
  function release() {
    buttons = 0;
    queue?.push(inputEvent("release"));
  }

  async function toggleControl() {
    if (busy) return;
    busy = true;
    const stop = controlling || control === Control.ControlStarting;
    await room.run(() => (stop ? Service.StopControl() : Service.StartControl()));
    busy = false;
  }

  const close = () => room.run(() => Service.Shrink());

  const togglePresent = () => room.run(() => (shownHere ? Service.StopBroadcast() : Service.Present(device.id)));

  onMount(() => stage.focus());
</script>

<svelte:window onkeydown={key} onkeyup={key} onblur={release} />

<div class="enlarged">
  <header class={{ controlling }}>
    <button class="quiet" onclick={close}>Izgaraya dön</button>
    <div>
      <h1>{device.name}</h1>
      <p role="status">{status}</p>
    </div>
    <button class={["present", { on: shownHere }]} onclick={togglePresent} disabled={!live && !shownHere}
      title="Bu ekranı öteki öğrencilere gösterir; öğrenciye söylenir">
      {shownHere ? "Göstermeyi bitir" : "Sınıfa göster"}
    </button>
    <button class="main" onclick={toggleControl} disabled={busy || (!live && !controlling)}>
      {controlling || control === Control.ControlStarting ? "Kontrolü bırak" : "Kontrol et"}
    </button>
  </header>

  {#if room.error}
    <div class="problem" role="alert">
      <p class="error">{room.error}</p>
      <button onclick={() => (room.error = "")}>Kapat</button>
    </div>
  {/if}

  <!-- svelte-ignore a11y_no_noninteractive_tabindex, a11y_no_noninteractive_element_interactions: it stands for the student's whole screen -->
  <section
    bind:this={stage}
    class={{ controlling, stale: !live }}
    tabindex="0"
    role="application"
    aria-label={`${device.name} ekranı`}
    onpointerdown={pointer}
    onpointermove={pointer}
    onpointerup={pointer}
    onpointercancel={release}
    onblur={release}
    oncontextmenu={(e) => e.preventDefault()}
    {@attach wheelListener}
  >
    <canvas bind:this={canvas} class={{ empty: drawn === 0 }}></canvas>
  </section>
</div>

<style>
  .enlarged { height: 100%; display: flex; flex-direction: column; background: var(--screen); }
  header {
    display: flex;
    align-items: center;
    gap: 1rem;
    padding: 0.6rem 1rem;
    background: var(--board);
    color: #fff;
    border-bottom: 5px solid var(--chalk);
  }
  header.controlling { border-bottom-color: var(--alarm); }
  header div { flex: 1; min-width: 0; }
  h1 { font-size: 1.25rem; overflow: hidden; text-overflow: ellipsis; white-space: nowrap; }
  header p { opacity: 0.85; }
  .quiet { background: transparent; border-color: rgb(255 255 255 / 0.45); color: #fff; }
  .quiet:hover { border-color: #fff; }
  .present { background: transparent; border-color: rgb(255 255 255 / 0.6); color: #fff; font-weight: 650; }
  .present.on { background: var(--chalk); border-color: var(--chalk); color: var(--ink); }
  .main { min-width: 9rem; color: var(--board-deep); font-weight: 650; }
  .controlling .main { background: var(--alarm); border-color: #fff; color: #fff; }
  .problem { display: flex; align-items: center; justify-content: space-between; gap: 1rem; padding: 0.6rem 1rem; background: #f7e3e0; }

  section { flex: 1; min-height: 0; padding: 0.5rem; touch-action: none; user-select: none; }
  section:focus-visible { outline: none; box-shadow: none; }
  section.controlling:focus { box-shadow: inset 0 0 0 3px var(--chalk); }
  canvas { display: block; width: 100%; height: 100%; object-fit: contain; }
  canvas.empty { visibility: hidden; }
  .stale canvas { opacity: 0.35; }
</style>
