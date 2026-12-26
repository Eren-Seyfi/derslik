<script lang="ts">
  import { tick } from "svelte";
  import { Service, type ChatEntry, type DeviceView } from "../../bindings/derslik/internal/teacher";
  import type { Classroom } from "./classroom.svelte";

  let { room, devices, student = $bindable(""), onclose }: {
    room: Classroom;
    devices: DeviceView[];
    student: string; // the open private chat, or "" for none
    onclose: () => void;
  } = $props();

  const chat = $derived(room.state!.chat);
  const names = $derived(new Map(devices.map((d) => [d.id, d.name])));
  let tab = $state<"class" | "students">(student ? "students" : "class");
  let text = $state("");
  let privateText = $state("");
  let messages = $state.raw<ChatEntry[]>([]);
  let list = $state<HTMLOListElement>();

  // The open private chat is read again whenever anything changes; reading
  // it counts it read.
  $effect(() => {
    void room.state;
    const id = student;
    if (!id) return;
    void Service.PrivateChat(id)
      .then((m) => {
        if (student === id) messages = m;
      })
      .catch(() => {});
  });

  // New messages scroll into view.
  $effect(() => {
    void messages;
    void chat.class.length;
    void tab;
    void tick().then(() => list?.lastElementChild?.scrollIntoView({ block: "end" }));
  });

  function setting(key: "hand" | "private" | "class", on: boolean) {
    void room.run(() => Service.SetChatSettings({ ...chat.settings, [key]: on }));
  }

  async function sendClass(e: SubmitEvent) {
    e.preventDefault();
    if (text.trim() && (await room.run(() => Service.SendClassChat(text)))) text = "";
  }

  async function sendPrivate(e: SubmitEvent) {
    e.preventDefault();
    const id = student;
    if (privateText.trim() && (await room.run(() => Service.SendPrivateChat(id, privateText)))) privateText = "";
  }

  function open(id: string) {
    messages = [];
    student = id;
    tab = "students";
  }

  function time(at: number): string {
    return new Date(at).toLocaleTimeString("tr-TR", { hour: "2-digit", minute: "2-digit" });
  }
</script>

<aside aria-label="Sohbet">
  <header>
    <h2>Sohbet</h2>
    <button class="close" onclick={onclose} aria-label="Sohbeti kapat">×</button>
  </header>

  <fieldset>
    <legend>Öğrenciler</legend>
    <label><input type="checkbox" checked={chat.settings.hand} onchange={(e) => setting("hand", e.currentTarget.checked)} /> söz isteyebilir</label>
    <label><input type="checkbox" checked={chat.settings.private} onchange={(e) => setting("private", e.currentTarget.checked)} /> öğretmene yazabilir</label>
    <label><input type="checkbox" checked={chat.settings.class} onchange={(e) => setting("class", e.currentTarget.checked)} /> sınıfa yazabilir</label>
  </fieldset>

  {#if chat.hands.length > 0}
    <section class="hands" aria-label="Söz isteyenler">
      <h3>Söz isteyenler</h3>
      <ol>
        {#each chat.hands as id (id)}
          <li>
            <span>✋ {names.get(id) ?? "Öğrenci"}</span>
            <button onclick={() => room.run(() => Service.LowerHand(id))}>Söz ver</button>
          </li>
        {/each}
      </ol>
    </section>
  {/if}

  <div class="tabs" role="tablist">
    <button role="tab" aria-selected={tab === "class"} class={{ on: tab === "class" }} onclick={() => (tab = "class")}>Sınıf</button>
    <button role="tab" aria-selected={tab === "students"} class={{ on: tab === "students" }} onclick={() => (tab = "students")}>
      Öğrenciler{#if chat.unread > 0}<b class="count">{chat.unread}</b>{/if}
    </button>
  </div>

  {#if tab === "class"}
    {#if !chat.settings.class}<p class="note">Öğrenciler sınıfa yazamıyor; yalnızca sizin yazdıklarınızı okuyorlar.</p>{/if}
    <ol class="messages" bind:this={list}>
      {#each chat.class as m (m.id)}
        <li class={{ teacher: m.teacher }}>
          <p class="meta"><b>{m.teacher ? "Siz" : m.from}</b> <time>{time(m.at)}</time></p>
          <p class="text">{m.text}</p>
          <button class="delete" onclick={() => room.run(() => Service.DeleteClassChat(m.id))} aria-label="Bu mesajı herkesten sil" title="Herkesten sil">Sil</button>
        </li>
      {:else}
        <li class="empty">Henüz mesaj yok.</li>
      {/each}
    </ol>
    <form onsubmit={sendClass}>
      <input bind:value={text} maxlength="500" placeholder="Sınıfa yazın" aria-label="Sınıfa mesaj" />
      <button class="primary" disabled={!text.trim()}>Gönder</button>
    </form>
  {:else if !student}
    <ul class="students">
      {#each devices as d (d.id)}
        <li>
          <button onclick={() => open(d.id)}>
            <span>{d.name}</span>
            {#if d.unread > 0}<b class="count" aria-label="{d.unread} yeni mesaj">{d.unread}</b>{/if}
          </button>
        </li>
      {/each}
    </ul>
  {:else}
    <div class="with">
      <button onclick={() => (student = "")} aria-label="Öğrenci listesine dön">‹</button>
      <h3>{names.get(student) ?? "Öğrenci"}</h3>
    </div>
    <ol class="messages" bind:this={list}>
      {#each messages as m (m.id)}
        <li class={{ teacher: m.teacher }}>
          <p class="meta"><b>{m.teacher ? "Siz" : m.from}</b> <time>{time(m.at)}</time></p>
          <p class="text">{m.text}</p>
        </li>
      {:else}
        <li class="empty">Henüz mesaj yok.</li>
      {/each}
    </ol>
    <form onsubmit={sendPrivate}>
      <input bind:value={privateText} maxlength="500" placeholder="Bu öğrenciye yazın" aria-label="Öğrenciye mesaj" />
      <button class="primary" disabled={!privateText.trim()}>Gönder</button>
    </form>
  {/if}
</aside>

<style>
  aside {
    width: 22rem;
    flex: none;
    display: flex;
    flex-direction: column;
    min-height: 0;
    border-left: 1px solid var(--line);
    background: #fff;
  }
  header { display: flex; align-items: center; justify-content: space-between; padding: 0.6rem 0.8rem 0.4rem 1rem; }
  h2 { margin: 0; font-size: 1.1rem; }
  .close { padding: 0 0.6rem; font-size: 1.3rem; line-height: 1.6; border-color: transparent; background: none; }
  fieldset { display: grid; gap: 0.3rem; margin: 0 1rem 0.6rem; padding: 0.5rem 0.7rem; border: 1px solid var(--line); border-radius: 6px; }
  legend { padding: 0 0.3rem; font-size: 0.8rem; color: var(--ink-soft); }
  label { display: flex; align-items: center; gap: 0.45rem; font-size: 0.9rem; }
  .hands { margin: 0 1rem 0.6rem; padding: 0.5rem 0.7rem; border-radius: 6px; background: #f6ecc8; }
  .hands h3 { margin: 0 0 0.3rem; font-size: 0.85rem; }
  .hands ol { margin: 0; padding: 0; list-style: none; display: grid; gap: 0.3rem; }
  .hands li { display: flex; align-items: center; justify-content: space-between; gap: 0.5rem; font-weight: 600; }
  .hands button { padding: 0.15rem 0.6rem; font-size: 0.85rem; background: var(--board); border-color: var(--board); color: #fff; }
  .tabs { display: flex; gap: 0.25rem; padding: 0 1rem; border-bottom: 1px solid var(--line); }
  .tabs button { border: none; border-bottom: 3px solid transparent; border-radius: 0; background: none; padding: 0.4rem 0.6rem; font-weight: 600; color: var(--ink-soft); }
  .tabs button.on { border-bottom-color: var(--board); color: var(--ink); }
  .count { display: inline-block; min-width: 1.3rem; margin-left: 0.35rem; padding: 0 0.35rem; border-radius: 999px; background: var(--chalk); color: var(--ink); font-size: 0.75rem; text-align: center; }
  .note { margin: 0.5rem 1rem 0; font-size: 0.8rem; color: var(--ink-soft); }
  .messages { flex: 1; min-height: 0; overflow: auto; margin: 0; padding: 0.6rem 1rem; list-style: none; display: grid; align-content: start; gap: 0.5rem; }
  .messages li { position: relative; padding: 0.4rem 0.6rem; border-radius: 6px; background: #eef2ef; }
  .messages li.teacher { background: #e1ecf8; }
  .messages li.empty { background: none; color: var(--ink-soft); font-size: 0.9rem; }
  .meta { margin: 0; font-size: 0.75rem; color: var(--ink-soft); }
  .meta b { color: var(--ink); }
  .text { margin: 0.1rem 0 0; overflow-wrap: anywhere; }
  .delete { position: absolute; top: 0.25rem; right: 0.3rem; padding: 0 0.4rem; font-size: 0.75rem; border-color: transparent; background: none; opacity: 0; }
  .messages li:hover .delete, .delete:focus-visible { opacity: 1; border-color: var(--line); }
  form { display: flex; gap: 0.4rem; padding: 0.6rem 1rem 0.8rem; border-top: 1px solid var(--line); }
  form input { flex: 1; min-width: 0; }
  .students { flex: 1; overflow: auto; margin: 0; padding: 0.4rem 0.6rem; list-style: none; }
  .students button { width: 100%; display: flex; justify-content: space-between; align-items: center; border-color: transparent; background: none; text-align: left; }
  .students button:hover { border-color: var(--line); }
  .with { display: flex; align-items: center; gap: 0.4rem; padding: 0.4rem 1rem 0; }
  .with h3 { margin: 0; font-size: 1rem; }
  .with button { padding: 0 0.6rem; font-size: 1.2rem; border-color: transparent; background: none; }
</style>
