<script lang="ts">
  import { onMount } from "svelte";
  import { Events } from "@wailsio/runtime";
  import { BroadcastPage } from "../../bindings/derslik/internal/shell";
  import { Mode } from "../../bindings/derslik/internal/student";
  import { Painter } from "../shared/painter";
  import Notice from "./Notice.svelte";

  let canvas: HTMLCanvasElement;
  let newest = 0;
  let notice = $state<Mode>(Mode.$zero);

  const painter = new Painter(() => canvas, () => newest, (seq) => `/broadcast?s=${seq}`, () => {});

  function picture(seq: number) {
    newest = seq;
    // The next broadcast must not start with the end of this one.
    if (seq === 0) canvas.getContext("2d")!.clearRect(0, 0, canvas.width, canvas.height);
    else void painter.draw();
  }

  onMount(() => {
    let heard = false;
    const off = [
      Events.On("broadcast:picture", (e: { data: number }) => picture(e.data)),
      Events.On("broadcast:notice", (e: { data: Mode }) => {
        heard = true;
        notice = e.data;
      }),
    ];
    void BroadcastPage.State().then((now) => {
      if (!heard) notice = now.notice;
      if (newest === 0 && now.seq !== 0) picture(now.seq);
    });
    return () => off.forEach((stop) => stop());
  });
</script>

<!-- The notice window may be covered by this one, so the page repeats it at the
     same place. It lies on the picture: beside it, the picture would have to
     shrink a little, and a shrunk picture is not sharp. -->
<main>
  {#if notice}<div><Notice mode={notice} /></div>{/if}
  <canvas bind:this={canvas} aria-label="Öğretmenin paylaştığı görüntü"></canvas>
</main>

<style>
  main { height: 100vh; position: relative; overflow: hidden; background: #000; }
  div { position: absolute; top: 0; left: 50%; width: 400px; transform: translateX(-50%); }
  canvas { display: block; width: 100%; height: 100%; object-fit: contain; }
</style>
