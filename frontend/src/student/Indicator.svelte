<script lang="ts">
  import { onMount, tick } from "svelte";
  import { Events } from "@wailsio/runtime";
  import { IndicatorPage } from "../../bindings/derslik/internal/shell";
  import { Mode } from "../../bindings/derslik/internal/student";
  import Notice from "./Notice.svelte";

  let mode = $state<Mode>(Mode.ModeWatch);

  // Capture and control wait for Shown: the text is in the page by then.
  async function show(next: Mode) {
    mode = next;
    await tick();
    await IndicatorPage.Shown(next);
  }

  onMount(() => {
    // Listen first, then ask, so that no change falls in between.
    const off = Events.On("indicator:mode", (e: { data: Mode }) => void show(e.data));
    void IndicatorPage.Mode().then(show);
    return off;
  });
</script>

<Notice {mode} />
