<script lang="ts">
  import { onMount, tick } from "svelte";
  import { Events } from "@wailsio/runtime";
  import { ChatPage } from "../../bindings/derslik/internal/shell";
  import { ChatState, type ChatMessage } from "../../bindings/derslik/internal/student";
  import { messageOf } from "../shared/errors";

  let chat = $state.raw(new ChatState());
  let tab = $state<"teacher" | "class">("teacher");
  let text = $state("");
  let error = $state("");
  let list = $state<HTMLOListElement>();

  const open = $derived(tab === "teacher" ? chat.settings.private : chat.settings.class);
  const shown = $derived<ChatMessage[]>((tab === "teacher" ? chat.private : chat.class) ?? []);
  const refused: Record<string, string> = {
    closed: "Öğretmen sohbeti kapattı.",
    slow: "Çok hızlı yazdınız; biraz bekleyip yeniden gönderin.",
  };

  onMount(() => {
    // Listen first, then ask, so that no change falls in between.
    const off = Events.On("chat:state", (e: { data: ChatState }) => {
      chat = e.data;
      if (document.hasFocus() && chat.unread > 0) void ChatPage.Read();
    });
    void ChatPage.State().then((s) => (chat = s));
    const onFocus = () => void ChatPage.Read();
    window.addEventListener("focus", onFocus);
    return () => {
      off();
      window.removeEventListener("focus", onFocus);
    };
  });

  // The newest message stays in view.
  $effect(() => {
    void shown.length;
    void tick().then(() => list?.lastElementChild?.scrollIntoView({ block: "end" }));
  });

  async function send(e: SubmitEvent) {
    e.preventDefault();
    error = "";
    try {
      await ChatPage.Send(tab, text);
      text = "";
    } catch (err) {
      error = messageOf(err);
    }
  }

  function time(at: number): string {
    return new Date(at).toLocaleTimeString("tr-TR", { hour: "2-digit", minute: "2-digit" });
  }
</script>

<main>
  <header>
    <div class="tabs" role="tablist">
      <button role="tab" aria-selected={tab === "teacher"} class={{ on: tab === "teacher" }} onclick={() => (tab = "teacher")}>Öğretmen</button>
      <button role="tab" aria-selected={tab === "class"} class={{ on: tab === "class" }} onclick={() => (tab = "class")}>Sınıf</button>
    </div>
    <label class={["hand", { up: chat.handUp }]} title={chat.settings.hand ? "" : "Öğretmen söz istemeyi kapattı"}>
      <input type="checkbox" checked={chat.handUp} disabled={!chat.connected || !chat.settings.hand}
        onchange={(e) => ChatPage.Raise(e.currentTarget.checked)} />
      ✋ {chat.handUp ? "Söz istendi" : "Söz iste"}
    </label>
  </header>

  {#if !chat.connected}
    <p class="note">Öğretmene bağlı değilsiniz.</p>
  {/if}

  <ol class="messages" bind:this={list} aria-live="polite">
    {#each shown as m (m.id)}
      <li class={{ mine: m.mine, teacher: m.teacher }}>
        <!-- The teacher's badge is drawn, not written: no student name can look like it. -->
        <p class="meta">
          {#if m.teacher}<span class="badge"><svg viewBox="0 0 24 24" aria-hidden="true"><path d="M3 9l9-5 9 5-9 5Z" /><path d="M7 11.5V16c3 2 7 2 10 0v-4.5" /></svg>Öğretmen</span>
          {:else}<b>{m.mine ? "Siz" : m.from}</b>{/if}
          <time>{time(m.at)}</time>
        </p>
        <p class="text">{m.text}</p>
      </li>
    {:else}
      <li class="empty">{tab === "teacher" ? "Öğretmene yazdıklarınızı yalnızca öğretmen görür." : "Sınıfa yazılanları herkes görür."}</li>
    {/each}
  </ol>

  {#if open}
    <form onsubmit={send}>
      {#if error || chat.refused}<p class="error" role="alert">{error || refused[chat.refused]}</p>{/if}
      <div>
        <input bind:value={text} maxlength="500" aria-label={tab === "teacher" ? "Öğretmene mesaj" : "Sınıfa mesaj"}
          placeholder={tab === "teacher" ? "Öğretmene yazın" : "Sınıfa yazın"} />
        <button class="primary" disabled={!text.trim() || !chat.connected}>Gönder</button>
      </div>
    </form>
  {:else}
    <p class="closed">{chat.connected ? "Öğretmen bu sohbeti kapattı. Yazılanları okuyabilirsiniz." : ""}</p>
  {/if}
</main>

<style>
  main { height: 100vh; display: flex; flex-direction: column; background: #fff; }
  header { display: flex; align-items: center; justify-content: space-between; gap: 0.5rem; padding: 0 0.8rem; border-bottom: 1px solid var(--line); }
  .tabs { display: flex; gap: 0.25rem; }
  .tabs button { border: none; border-bottom: 3px solid transparent; border-radius: 0; background: none; padding: 0.6rem 0.6rem 0.45rem; font-weight: 600; color: var(--ink-soft); }
  .tabs button.on { border-bottom-color: var(--board); color: var(--ink); }
  .hand { display: flex; align-items: center; gap: 0.35rem; padding: 0.2rem 0.6rem; border: 1px solid var(--line); border-radius: 999px; font-size: 0.9rem; font-weight: 600; cursor: pointer; }
  .hand.up { background: #f6ecc8; border-color: var(--chalk); }
  .hand:has(input:disabled) { opacity: 0.5; cursor: default; }
  .note, .closed { margin: 0; padding: 0.5rem 1rem; font-size: 0.85rem; color: var(--ink-soft); }
  .note { background: #f7e3e0; }
  .closed { border-top: 1px solid var(--line); padding: 0.8rem 1rem; }
  .messages { flex: 1; min-height: 0; overflow: auto; margin: 0; padding: 0.7rem 0.9rem; list-style: none; display: grid; align-content: start; gap: 0.5rem; }
  .messages li { max-width: 85%; padding: 0.4rem 0.6rem; border-radius: 8px; background: #eef2ef; }
  .messages li.teacher { background: #e1ecf8; }
  .messages li.mine { justify-self: end; background: #dcefe2; }
  .messages li.empty { max-width: none; background: none; color: var(--ink-soft); font-size: 0.9rem; }
  .meta { margin: 0; font-size: 0.75rem; color: var(--ink-soft); }
  .meta b { color: var(--ink); }
  .badge { display: inline-flex; align-items: center; gap: 0.25rem; padding: 0 0.4rem; border-radius: 999px; background: #1f5fbf; color: #fff; font-weight: 700; }
  .badge svg { width: 0.85rem; fill: none; stroke: currentColor; stroke-width: 2; stroke-linejoin: round; }
  .text { margin: 0.1rem 0 0; overflow-wrap: anywhere; }
  form { padding: 0.6rem 0.9rem 0.8rem; border-top: 1px solid var(--line); }
  form div { display: flex; gap: 0.4rem; }
  form input { flex: 1; min-width: 0; }
  .error { margin: 0 0 0.4rem; font-size: 0.85rem; }
</style>
