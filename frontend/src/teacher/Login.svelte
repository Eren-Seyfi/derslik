<script lang="ts">
  import { Service } from "../../bindings/derslik/internal/teacher";
  import type { Classroom } from "./classroom.svelte";

  let { room, first }: { room: Classroom; first: boolean } = $props();

  const minLength = 8;
  let password = $state("");
  let repeat = $state("");
  let busy = $state(false);
  let field: HTMLInputElement;

  const problem = $derived(
    !first || password === ""
      ? ""
      : [...password].length < minLength
        ? `Parola en az ${minLength} karakter olmalı.`
        : repeat !== "" && repeat !== password
          ? "Parolalar aynı değil."
          : "",
  );
  const ready = $derived(password !== "" && problem === "" && (!first || repeat === password));

  async function submit(event: SubmitEvent) {
    event.preventDefault();
    if (!ready || busy) return;
    busy = true;
    const ok = await room.run(() => (first ? Service.SetPassword(password) : Service.Unlock(password)));
    busy = false;
    password = repeat = "";
    if (!ok) field?.focus();
  }
</script>

<main>
  <form onsubmit={submit}>
    <h1>{first ? "Öğretmen parolasını belirleyin" : "Öğretmen parolası"}</h1>
    {#if first}
      <p class="warning">
        Bu parolayı unutursanız ve yedeğiniz yoksa tüm öğrenci bilgisayarlarını yeniden eşleştirmeniz gerekir.
        Parolayı güvenli bir yere not edin.
      </p>
    {/if}

    <label for="password">Parola</label>
    <!-- svelte-ignore a11y_autofocus: the only thing to do in this window -->
    <input id="password" type="password" bind:value={password} bind:this={field} readonly={busy}
      autocomplete={first ? "new-password" : "current-password"} autofocus />
    {#if first}
      <label for="repeat">Parola, bir kez daha</label>
      <input id="repeat" type="password" bind:value={repeat} readonly={busy} autocomplete="new-password" />
    {/if}

    <p class="error" role="alert">{problem || room.error}</p>
    <button class="primary" disabled={!ready || busy}>
      {#if busy}Açılıyor…{:else if first}Parolayı belirle{:else}Sınıfı aç{/if}
    </button>
  </form>
</main>

<style>
  main { height: 100vh; display: grid; place-items: center; background: var(--board); overflow: auto; }
  form { width: min(27rem, calc(100vw - 2rem)); display: grid; gap: 0.5rem; padding: 2rem; border-radius: 10px; background: var(--wall); }
  label { margin-top: 0.5rem; font-weight: 600; }
  .warning { padding-left: 0.75rem; border-left: 4px solid var(--chalk); }
  .error { min-height: 1.5rem; }
</style>
