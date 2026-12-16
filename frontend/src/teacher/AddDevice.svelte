<script lang="ts">
  import { onMount, tick } from "svelte";
  import { Service, type AddResult, type CandidateView } from "../../bindings/derslik/internal/teacher";
  import Dialog from "../shared/Dialog.svelte";
  import { messageOf } from "../shared/errors";

  let { onclose }: { onclose: () => void } = $props();

  let code = $state("");
  let busy = $state(false);
  let error = $state("");
  let added = $state<string[]>([]);
  let candidates = $state.raw<CandidateView[]>([]);
  let field: HTMLInputElement;

  onMount(() => {
    field.focus();
    Service.OpenAdding().catch((e) => (error = messageOf(e)));
    return () => void Service.CloseAdding().catch(() => {});
  });

  /** "k7m4" becomes "K7M-4"; the dash is only for reading. */
  function format(text: string): string {
    // Plain toUpperCase on purpose: codes are not Turkish words.
    const clean = text.toUpperCase().replace(/[^A-Z0-9]/g, "").slice(0, 6);
    return clean.length > 3 ? `${clean.slice(0, 3)}-${clean.slice(3)}` : clean;
  }

  function typed(event: Event & { currentTarget: HTMLInputElement }) {
    const grew = event.currentTarget.value.length > code.length;
    code = format(event.currentTarget.value);
    event.currentTarget.value = code;
    // The last character sends the code, so a whole lab needs no mouse.
    if (grew && code.length === 7) void finish(Service.AddDevice(code));
  }

  async function finish(request: Promise<AddResult>) {
    if (busy) return;
    busy = true;
    error = "";
    candidates = [];
    try {
      const result = await request;
      if (result.added) {
        added.unshift(result.added);
        code = "";
      } else {
        candidates = result.candidates ?? [];
      }
    } catch (e) {
      error = messageOf(e);
    }
    busy = false;
    await tick();
    if (candidates.length === 0) field?.select();
  }

  function submit(event: SubmitEvent) {
    event.preventDefault();
    if (!busy) void finish(Service.AddDevice(code));
  }
</script>

<Dialog title="Cihaz ekle" {onclose}>
  <form onsubmit={submit}>
    <label for="code">Öğrenci ekranındaki kod</label>
    <input id="code" value={code} oninput={typed} bind:this={field} readonly={busy}
      placeholder="K7M-4XP" autocomplete="off" spellcheck="false" aria-describedby="add-status" />
    <p id="add-status" role="status" class={{ error }}>
      {#if busy}Bilgisayar aranıyor…
      {:else if error}{error}
      {:else if added.length > 0}{added[0]} eklendi. Sıradaki kodu girebilirsiniz.
      {:else}Son karakteri girince bilgisayar kendiliğinden eklenir.{/if}
    </p>
  </form>

  {#if candidates.length > 0}
    <p>Bu koda benzeyen birden fazla bilgisayar var. Kodu gösteren bilgisayarı seçin:</p>
    <ul>
      {#each candidates as c (c.id)}
        <li><button onclick={() => finish(Service.ChooseDevice(c.id))}>{c.hostname} <span class="soft">{c.address}</span></button></li>
      {/each}
    </ul>
  {/if}

  {#if added.length > 0}
    <p class="soft">Bu oturumda eklenenler ({added.length}): {added.join(", ")}</p>
  {/if}
  <div class="end"><button onclick={onclose}>Bitti</button></div>
</Dialog>

<style>
  form { display: grid; grid-template-columns: minmax(0, 1fr); gap: 0.4rem; margin-top: 0.75rem; }
  label { font-weight: 600; }
  input { width: 100%; min-width: 0; font-size: 2rem; font-weight: 650; letter-spacing: 0.08em; text-align: center; font-variant-numeric: tabular-nums; }
  input::placeholder { color: var(--line); }
  #add-status { min-height: 3rem; }
  ul { margin: 0.5rem 0; padding: 0; list-style: none; display: grid; gap: 0.4rem; }
  li button { width: 100%; text-align: left; }
  .end { display: flex; justify-content: flex-end; margin-top: 1rem; }
</style>
