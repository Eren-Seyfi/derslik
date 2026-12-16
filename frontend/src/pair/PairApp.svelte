<script lang="ts">
  import { onMount } from "svelte";
  import { PairMode, type PairState } from "../../bindings/derslik/internal/student";
  import { messageOf } from "../shared/errors";

  let pair = $state.raw<PairState>();
  let address = $state("");
  let error = $state("");
  let creating = $state(false);

  const remaining = $derived.by(() => {
    const s = pair?.secondsLeft ?? 0;
    return `${Math.floor(s / 60)}:${String(s % 60).padStart(2, "0")}`;
  });

  async function refresh() {
    pair = await PairMode.State();
  }

  async function act(command: () => Promise<void>) {
    await command();
    await refresh();
  }

  async function createIdentity() {
    creating = true;
    error = "";
    try {
      await PairMode.CreateIdentity();
    } catch (e) {
      error = messageOf(e);
    }
    creating = false;
    await refresh();
  }

  async function saveAddress(event: SubmitEvent) {
    event.preventDefault();
    error = "";
    try {
      await PairMode.SetAddress(address);
      await refresh();
    } catch (e) {
      error = messageOf(e);
    }
  }

  onMount(() => {
    void refresh().then(() => (address = pair?.address ?? ""));
    const timer = setInterval(refresh, 500);
    return () => clearInterval(timer);
  });
</script>

<main>
  {#if pair?.pairedName}
    <h1>Eşleştirildi</h1>
    <p class="done">Bu bilgisayar artık <strong>{pair.pairedName}</strong> öğretmen bilgisayarına bağlı.</p>
    <p class="soft">Bu pencereyi kapatabilirsiniz.</p>
  {:else if pair?.problem}
    <h1>Eşleştirme yapılamıyor</h1>
    <p class="error">{pair.problem}</p>
  {:else if pair?.noIdentity}
    <h1>Bu bilgisayarın kimliği henüz yok</h1>
    <p>Her bilgisayarın kendine ait bir kimliği olur. Öğretmen bu bilgisayarı onunla tanır.</p>
    <div class="answer">
      <button class="primary" onclick={createIdentity} disabled={creating}>{creating ? "Windows izni bekleniyor…" : "Kimliği oluştur"}</button>
    </div>
    <p class="error" role="alert">{error}</p>
  {:else if pair?.saving}
    <h1>Yönetici izni bekleniyor</h1>
    <p class="done">Windows bu değişiklik için izin istiyor. Önce <strong>Evet</strong> deyin, sonra açılan soruda öğretmenin adını denetleyip onaylayın.</p>
    <p class="soft">Pencereyi görmüyorsanız görev çubuğunda yanıp sönen simgeye tıklayın.</p>
  {:else if pair?.request}
    <h1>{pair.request} bağlanmak istiyor</h1>
    <p>Onaylarsanız bu öğretmen bilgisayarı, ders sırasında bu ekranı izleyebilir ve kontrol edebilir.</p>
    <div class="answer">
      <button class="primary" onclick={() => act(PairMode.Approve)}>Onayla</button>
      <button onclick={() => act(PairMode.Reject)}>Reddet</button>
    </div>
  {:else if pair}
    {#if pair.code}
      <h1>Bu kodu öğretmen bilgisayarına yazın</h1>
      <p class="code" aria-label={`Kod: ${[...pair.code].join(" ")}`}>{pair.code}</p>
      <p class="soft center">
        Yeni koda {remaining}{#if pair.failures > 0}, hatalı deneme: {pair.failures}{/if}
      </p>
    {:else}
      <h1>Öğretmen bekleniyor</h1>
      <p>Bu bilgisayar öğretmenin listesinde <strong>{pair.hostname}</strong> adıyla görünür.</p>
      <p>Öğretmen bilgisayarında “Ağdaki cihazları tara”ya, sonra bu bilgisayarın yanındaki “Bağlantı kur”a basın. Onay sorusu burada çıkar.</p>
      <div class="answer"><button onclick={() => act(PairMode.ShowCode)}>Kodu şimdi göster</button></div>
    {/if}

    {#if pair.currentName}
      <p class="note">Şu anda <strong>{pair.currentName}</strong> ile eşleşmiş. Yeni eşleştirme bunun yerine geçer.</p>
    {/if}

    <details open={pair.address !== ""}>
      <summary>Öğretmen bulunamıyorsa</summary>
      <form onsubmit={saveAddress}>
        <label for="address">Öğretmen bilgisayarının IP adresi</label>
        <div>
          <input id="address" bind:value={address} placeholder="192.168.1.10" autocomplete="off" />
          <button>Bu adresi kullan</button>
        </div>
        <p class={error ? "error" : "soft"} role="status">
          {#if error}{error}{:else if pair.address}{pair.address} adresine bağlanılıyor. Otomatik aramaya dönmek için alanı boş bırakıp kaydedin.{/if}
        </p>
      </form>
    </details>
  {/if}
</main>

<style>
  main { height: 100vh; overflow: auto; padding: 1.75rem 2rem; display: flex; flex-direction: column; gap: 0.75rem; }
  .code {
    margin-top: 0.5rem;
    padding: 1.1rem 0;
    border-radius: 8px;
    background: var(--board);
    color: #fff;
    text-align: center;
    font-size: 3.5rem;
    line-height: 1;
    font-weight: 650;
    letter-spacing: 0.08em;
    font-variant-numeric: tabular-nums;
    user-select: text;
  }
  .answer { display: flex; gap: 0.75rem; margin: 0.5rem 0; }
  .answer button { padding: 0.75rem 1.5rem; font-size: 1.1rem; }
  .center { text-align: center; }
  .done { font-size: 1.15rem; }
  .note { padding-left: 0.75rem; border-left: 4px solid var(--chalk); }
  summary { cursor: pointer; }
  form { display: grid; gap: 0.35rem; margin-top: 0.6rem; }
  form div { display: flex; gap: 0.5rem; }
  input { flex: 1; min-width: 0; }
</style>
