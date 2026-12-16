<script lang="ts">
  import { onMount, tick } from "svelte";
  import { Service, type AddResult, type CandidateView, type NearbyDevice } from "../../bindings/derslik/internal/teacher";
  import Dialog from "../shared/Dialog.svelte";
  import { messageOf } from "../shared/errors";

  let { fingerprint, onclose }: { fingerprint: string; onclose: () => void } = $props();

  let code = $state("");
  let busy = $state(false);
  let error = $state("");
  let added = $state<string[]>([]);
  let candidates = $state.raw<CandidateView[]>([]);
  let nearby = $state.raw<NearbyDevice[]>([]);
  let scanning = $state(true);
  let field: HTMLInputElement;

  const asked = $derived(nearby.find((d) => d.asked));
  let approved = ""; // the request whose approval has moved the focus already

  // Student computers call every second, so a few seconds show them all.
  const scanTime = 3000;
  let scanEnd: ReturnType<typeof setTimeout>;
  function scan() {
    scanning = true;
    clearTimeout(scanEnd);
    scanEnd = setTimeout(() => (scanning = false), scanTime);
    void look();
  }

  async function look() {
    try {
      nearby = await Service.Nearby();
    } catch {
      return; // the dialog is opening or closing
    }
    if (asked?.answer !== "approved") approved = "";
    else if (approved !== asked.id) {
      approved = asked.id;
      field.focus();
    }
  }

  async function connect(device: NearbyDevice) {
    error = "";
    try {
      await Service.Connect(device.id);
    } catch (e) {
      error = messageOf(e);
    }
    await look();
  }

  onMount(() => {
    Service.OpenAdding().then(scan, (e) => {
      error = messageOf(e);
      scanning = false;
    });
    const timer = setInterval(look, 700);
    return () => {
      clearInterval(timer);
      clearTimeout(scanEnd);
      void Service.CloseAdding().catch(() => {});
    };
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

<Dialog title="Ağdaki cihazlar" {onclose}>
  <section aria-label="Bulunan bilgisayarlar">
    {#if nearby.length > 0}
      <ul>
        {#each nearby as d (d.id)}
          <li class={["device", { asked: d.asked }]}>
            <div>
              <strong>{d.hostname}</strong> <span class="soft">{d.address}</span>
              {#if d.asked && !added.includes(d.hostname)}
                <p role="status" class={{ error: d.answer === "rejected" }}>
                  {#if d.answer === "approved"}Onaylandı. Öğrenci ekranındaki kodu aşağıya yazın.
                  {:else if d.answer === "rejected"}Öğrenci ekranında reddedildi. 30 saniye sonra yeniden sorabilirsiniz.
                  {:else}Öğrenci ekranında onay bekleniyor…{/if}
                </p>
              {:else if d.known}
                <p class="soft">Zaten listenizde.</p>
              {/if}
            </div>
            {#if d.answer !== "approved"}
              <button class="connect" onclick={() => connect(d)} disabled={busy || (d.asked && d.answer === "")}>
                <svg viewBox="0 0 24 24" aria-hidden="true"><path d="M9 15l6-6M10.5 6.5l1.6-1.6a4.6 4.6 0 0 1 6.5 6.5L17 13M13.5 17.5l-1.6 1.6a4.6 4.6 0 0 1-6.5-6.5L7 11" /></svg>
                Bağlantı kur
              </button>
            {/if}
          </li>
        {/each}
      </ul>
    {:else if added.length > 0}
      <p>Bekleyen başka bilgisayar yok.</p>
    {:else if !scanning}
      <p>Bekleyen bilgisayar bulunamadı. Öğrenci bilgisayarında Başlat menüsünden “Öğretmenle eşleştir”i açın ve iki bilgisayarın aynı ağda olduğunu denetleyin.</p>
    {/if}
    <button onclick={scan} disabled={scanning}>{scanning ? "Ağ taranıyor…" : "Yeniden tara"}</button>
  </section>

  <form onsubmit={submit}>
    <label for="code">Öğrenci ekranındaki kod</label>
    <input id="code" value={code} oninput={typed} bind:this={field} readonly={busy}
      placeholder="K7M-4XP" autocomplete="off" spellcheck="false" aria-describedby="add-status" />
    <p id="add-status" role="status" class={{ error }}>
      {#if busy}Bağlanılıyor. Öğrenci ekranında Windows izin isterse Evet deyin.
      {:else if error}{error}
      {:else if added.length > 0}{added[0]} eklendi. Sıradaki kodu girebilirsiniz.
      {:else}Kod, öğrenci ekranında onaydan sonra görünür.{/if}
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
  <p class="soft">Öğrenci bilgisayarında sorulursa bu bilgisayarın parmak izi: <span class="print">{fingerprint}</span></p>
  <div class="end"><button onclick={onclose}>Bitti</button></div>
</Dialog>

<style>
  section { display: grid; justify-items: start; gap: 0.6rem; margin-top: 0.75rem; padding-bottom: 1rem; border-bottom: 1px solid var(--line); }
  section ul { width: 100%; max-height: 40vh; overflow: auto; }
  .device { display: flex; align-items: center; gap: 0.75rem; padding: 0.5rem 0.75rem; border: 1px solid var(--line); border-radius: 6px; background: #fff; }
  .device.asked { border-color: var(--board); }
  .device div { flex: 1; min-width: 0; overflow-wrap: anywhere; }
  .connect { display: flex; align-items: center; gap: 0.4rem; width: auto; white-space: nowrap; }
  svg { width: 1.2rem; fill: none; stroke: currentColor; stroke-width: 2; stroke-linecap: round; stroke-linejoin: round; }
  form { display: grid; grid-template-columns: minmax(0, 1fr); gap: 0.4rem; margin-top: 0.75rem; }
  label { font-weight: 600; }
  input { width: 100%; min-width: 0; font-size: 2rem; font-weight: 650; letter-spacing: 0.08em; text-align: center; font-variant-numeric: tabular-nums; }
  input::placeholder { color: var(--line); }
  #add-status { min-height: 3rem; }
  ul { margin: 0.5rem 0; padding: 0; list-style: none; display: grid; gap: 0.4rem; }
  form + p + ul button { width: 100%; text-align: left; }
  .print { white-space: nowrap; font-variant-numeric: tabular-nums; user-select: text; }
  .end { display: flex; justify-content: flex-end; margin-top: 1rem; }
</style>
