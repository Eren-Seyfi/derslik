<script lang="ts">
  import { Service } from "../../bindings/derslik/internal/teacher";
  import Dialog from "../shared/Dialog.svelte";
  import { messageOf } from "../shared/errors";

  let { onclose, devPassword = "" }: { onclose: () => void; devPassword?: string } = $props();

  const minLength = 8;
  let teacher = $state("");
  let password = $state("");
  let repeat = $state("");
  let busy = $state(false);
  let error = $state("");
  let saved = $state("");

  const problem = $derived(
    password !== "" && [...password].length < minLength
      ? `Yedek parolası en az ${minLength} karakter olmalı.`
      : repeat !== "" && repeat !== password
        ? "Yedek parolaları aynı değil."
        : "",
  );
  const ready = $derived(teacher !== "" && password !== "" && problem === "" && repeat === password);

  async function submit(event: SubmitEvent) {
    event.preventDefault();
    if (!ready || busy) return;
    busy = true;
    error = "";
    try {
      saved = await Service.SaveBackup(teacher, password);
    } catch (e) {
      error = messageOf(e);
    }
    busy = false;
  }
</script>

<Dialog title={saved ? "Yedek kaydedildi" : "Yedek al"} {onclose}>
  {#if saved}
    <p><strong>{saved}</strong> dosyasını USB bellek gibi bu bilgisayarın dışında bir yerde, parolasını da ayrı bir yerde saklayın.</p>
    <p>Yeni cihaz eklediğinizde yeniden yedek alın.</p>
    <div><button class="primary" onclick={onclose}>Bitti</button></div>
  {:else}
    <p>Yedek, cihaz listenizi ve öğretmen kimliğinizi içerir. Başka bir bilgisayara taşınmak ya da unutulan öğretmen parolasını yenilemek için kullanılır.</p>
    <form onsubmit={submit}>
      <label for="backup-teacher">Öğretmen parolanız</label>
      {#if devPassword}
        <p class="dev">Geliştirme sürümü: parola <strong>{devPassword}</strong>
          <button type="button" onclick={() => (teacher = devPassword)} disabled={busy}>Doldur</button></p>
      {/if}
      <input id="backup-teacher" type="password" bind:value={teacher} readonly={busy} autocomplete="current-password" />
      <label for="backup-password">Yedek için yeni bir parola</label>
      <input id="backup-password" type="password" bind:value={password} readonly={busy} autocomplete="new-password" />
      <label for="backup-repeat">Yedek parolası, bir kez daha</label>
      <input id="backup-repeat" type="password" bind:value={repeat} readonly={busy} autocomplete="new-password" />
      <p class="error" role="alert">{problem || error}</p>
      <div>
        <button type="button" onclick={onclose} disabled={busy}>Vazgeç</button>
        <button class="primary" disabled={!ready || busy}>{busy ? "Hazırlanıyor…" : "Yedeği kaydet"}</button>
      </div>
    </form>
  {/if}
</Dialog>

<style>
  .dev { display: flex; align-items: center; gap: 0.5rem; margin: 0; font-size: 0.9rem; }
  p { margin: 0.5rem 0; }
  form { display: grid; gap: 0.4rem; }
  label { margin-top: 0.4rem; font-weight: 600; }
  .error { min-height: 1.5rem; }
  div { display: flex; justify-content: flex-end; gap: 0.5rem; margin-top: 0.5rem; }
</style>
