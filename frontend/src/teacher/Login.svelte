<script lang="ts">
  import { Service } from "../../bindings/derslik/internal/teacher";
  import type { Classroom } from "./classroom.svelte";

  let { room, first }: { room: Classroom; first: boolean } = $props();

  const minLength = 8;
  let restoring = $state(false);
  let file = $state("");
  let backupPassword = $state("");
  let password = $state("");
  let repeat = $state("");
  let busy = $state(false);
  let field = $state<HTMLInputElement>();

  const choosing = $derived(first || restoring); // a new teacher password is set
  const problem = $derived(
    !choosing || password === ""
      ? ""
      : [...password].length < minLength
        ? `Parola en az ${minLength} karakter olmalı.`
        : repeat !== "" && repeat !== password
          ? "Parolalar aynı değil."
          : "",
  );
  const ready = $derived(
    password !== "" && problem === "" && (!choosing || repeat === password) && (!restoring || (file !== "" && backupPassword !== "")),
  );

  async function submit(event: SubmitEvent) {
    event.preventDefault();
    if (!ready || busy) return;
    busy = true;
    const ok = await room.run(() =>
      restoring
        ? Service.RestoreBackup(backupPassword, password)
        : first
          ? Service.SetPassword(password)
          : Service.Unlock(password),
    );
    busy = false;
    if (restoring) {
      backupPassword = ""; // the new password was fine; only the backup's is typed again
      return;
    }
    password = repeat = "";
    if (!ok) field?.focus();
  }

  async function choose() {
    let name = "";
    if (await room.run(async () => (name = await Service.ChooseBackup()))) file = name || file;
  }

  // A development build shows its password, so that trying things out needs no memory.
  function fillDev() {
    password = repeat = room.state?.devPassword ?? "";
  }

  function turn(to: boolean) {
    restoring = to;
    room.error = file = backupPassword = password = repeat = "";
  }
</script>

<main>
  <form onsubmit={submit}>
    <h1>{restoring ? "Yedekten geri yükle" : first ? "Öğretmen parolasını belirleyin" : "Öğretmen parolası"}</h1>
    {#if restoring}
      <p>Cihaz listesi ve öğretmen kimliği yedekten alınır. Öğrenci bilgisayarlarını yeniden eşleştirmeniz gerekmez.</p>
      {#if !first}
        <p class="warning">Bu bilgisayardaki cihaz listesi ve parola, yedektekiyle değişir. Yedekten sonra eklenen cihazları yeniden eşleştirmeniz gerekir.</p>
      {/if}
      <p class="warning">Aynı yedeği iki bilgisayarda birden kullanmayın. Öğrenciler hangisine bağlanacağını bilemez.</p>
      <div class="file">
        <button type="button" onclick={choose} disabled={busy}>Yedek dosyası seç</button>
        <span>{file || "Dosya seçilmedi"}</span>
      </div>
      <label for="backup">Yedek parolası</label>
      <input id="backup" type="password" bind:value={backupPassword} readonly={busy} autocomplete="off" />
    {:else if first}
      <p class="warning">
        Bu parolayı unutursanız ve yedeğiniz yoksa tüm öğrenci bilgisayarlarını yeniden eşleştirmeniz gerekir.
        Parolayı güvenli bir yere not edin.
      </p>
    {/if}

    <label for="password">{restoring ? "Bu bilgisayar için yeni öğretmen parolası" : "Parola"}</label>
    <!-- svelte-ignore a11y_autofocus: the only thing to do in this window -->
    <input id="password" type="password" bind:value={password} bind:this={field} readonly={busy}
      autocomplete={choosing ? "new-password" : "current-password"} autofocus />
    {#if choosing}
      <label for="repeat">Parola, bir kez daha</label>
      <input id="repeat" type="password" bind:value={repeat} readonly={busy} autocomplete="new-password" />
    {/if}

    {#if room.state?.devPassword}
      <p class="dev">Geliştirme sürümü: öğretmen parolası <strong>{room.state.devPassword}</strong>
        <button type="button" onclick={fillDev} disabled={busy}>Doldur</button></p>
    {/if}
    <p class="note">Parola bu Windows hesabı için hatırlanır, program bir sonraki açılışta sormaz. Yeniden sorulmasını isterseniz programdaki “Oturumu kapat”a basın.</p>
    <p class="error" role="alert">{problem || room.error}</p>
    <button class="primary" disabled={!ready || busy}>
      {#if busy}Açılıyor…{:else if restoring}Geri yükle{:else if first}Parolayı belirle{:else}Sınıfı aç{/if}
    </button>
    <button type="button" class="other" onclick={() => turn(!restoring)} disabled={busy}>
      {restoring ? "Vazgeç" : first ? "Yedeğim var, geri yükle" : "Parolayı unuttum, yedekten geri yükle"}
    </button>
  </form>
</main>

<style>
  main { height: 100vh; display: grid; place-items: center; background: var(--board); overflow: auto; }
  form { width: min(27rem, calc(100vw - 2rem)); display: grid; gap: 0.5rem; margin: 1rem 0; padding: 2rem; border-radius: 10px; background: var(--wall); }
  label { margin-top: 0.5rem; font-weight: 600; }
  .warning { padding-left: 0.75rem; border-left: 4px solid var(--chalk); }
  .dev { display: flex; flex-wrap: wrap; align-items: center; gap: 0.5rem; padding: 0.5rem 0.75rem; border-radius: 6px; background: var(--chalk); color: var(--ink); }
  .note { margin-top: 0.5rem; font-size: 0.9rem; color: var(--ink-soft); }
  .error { min-height: 1.5rem; }
  .file { display: flex; align-items: center; gap: 0.75rem; margin-top: 0.5rem; }
  .file span { min-width: 0; overflow-wrap: anywhere; }
  .other { border-color: transparent; background: none; text-decoration: underline; }
</style>
