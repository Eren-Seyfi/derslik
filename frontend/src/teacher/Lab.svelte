<script lang="ts">
  import { onMount } from "svelte";
  import { Lock, Service, type DeviceView, type FilesView } from "../../bindings/derslik/internal/teacher";
  import AddByAddress from "./AddByAddress.svelte";
  import ChatPanel from "./ChatPanel.svelte";
  import Backup from "./Backup.svelte";
  import type { Classroom } from "./classroom.svelte";
  import DeviceEdit from "./DeviceEdit.svelte";
  import DeviceTile from "./DeviceTile.svelte";
  import Info from "./Info.svelte";
  import { newerStudent } from "./info";
  import RemoveDevice from "./RemoveDevice.svelte";
  import Scan from "./Scan.svelte";
  import SendFiles from "./SendFiles.svelte";
  import SignOut from "./SignOut.svelte";

  let { room, devices, lesson, lock, broadcasting, files, onboard }: {
    room: Classroom;
    onboard: () => void;
    devices: DeviceView[];
    lesson: boolean;
    lock: Lock;
    broadcasting: boolean;
    files: FilesView;
  } = $props();

  const locked = $derived(lock !== Lock.LockOff);
  const lockText = $derived(
    lock === Lock.LockScreen
      ? broadcasting ? "Klavye ve fareler kilitli, yayın görünüyor." : "Ekranlar kilitli."
      : lock === Lock.LockInput ? "Klavye ve fareler kilitli." : "",
  );

  let adding = $state<"" | "scan" | "address">("");
  let backingUp = $state(false);
  let sending = $state(false);
  let signingOut = $state(false);
  let showingInfo = $state(false);
  let chatOpen = $state(false);
  let chatWith = $state(""); // the student whose private chat is open
  const chat = $derived(room.state?.chat);
  const waiting = $derived((chat?.unread ?? 0) + (chat?.hands.length ?? 0));
  const warning = $derived(room.update ? newerStudent(room.update) : "");
  let removing = $state.raw<DeviceView>();
  let editingId = $state("");
  // Follows the list from Go, so the dialog shows the device as it is now.
  const editing = $derived(devices.find((d) => d.id === editingId));
  let busy = $state(false);
  let now = $state(Date.now());

  // While dragging, the grid shows the order the drop would save. Saving hands
  // control back to the order that comes from Go.
  let dragged = $state("");
  let draft = $state.raw<string[]>();
  const shown = $derived(
    draft ? draft.flatMap((id) => devices.find((d) => d.id === id) ?? []) : devices,
  );

  const online = $derived(devices.filter((d) => d.status !== "offline" && d.status !== "update").length);
  const clock = $derived.by(() => {
    const s = Math.max(0, Math.floor((now - room.lessonStart) / 1000));
    const mm = String(Math.floor(s / 60) % 60).padStart(2, "0");
    const ss = String(s % 60).padStart(2, "0");
    return s >= 3600 ? `${Math.floor(s / 3600)}:${mm}:${ss}` : `${mm}:${ss}`;
  });

  onMount(() => {
    const timer = setInterval(() => (now = Date.now()), 1000);
    return () => clearInterval(timer);
  });

  async function toggleLesson() {
    busy = true;
    await room.run(() => (lesson ? Service.StopLesson() : Service.StartLesson()));
    now = Date.now();
    busy = false;
  }

  async function remove() {
    const id = removing?.id; // read before closing the dialog clears it
    removing = undefined;
    editingId = "";
    if (id) await room.run(() => Service.RemoveDevice(id));
  }

  function moved(id: string, to: number): string[] {
    const ids = shown.map((d) => d.id).filter((other) => other !== id);
    ids.splice(to, 0, id);
    return ids;
  }

  async function save(ids: string[]) {
    draft = ids;
    await room.run(() => Service.ReorderDevices(ids));
    draft = undefined;
  }

  function dragOver(event: DragEvent, index: number) {
    if (!dragged) return;
    event.preventDefault();
    if (shown[index]?.id !== dragged) draft = moved(dragged, index);
  }

  async function drop(event: DragEvent) {
    event.preventDefault();
    dragged = "";
    if (draft) await save(draft);
  }

  function dragEnd() {
    if (dragged) draft = undefined; // dropped outside the grid
    dragged = "";
  }

  function moveBy(index: number, step: number) {
    const to = index + step;
    if (to >= 0 && to < shown.length) void save(moved(shown[index]!.id, to));
  }
</script>

<div class="lab">
  <header class={{ lesson, locked }}>
    <div>
      <h1>{#if lesson}Ders sürüyor <time>{clock}</time>{:else}Ders başlamadı{/if}</h1>
      <p>
        {#if devices.length > 0}{devices.length} bilgisayardan {online} tanesi bağlı.{/if}
        {lesson ? "Bağlı ekranlar izleniyor." : "Ekranlar izlenmiyor."}
        {lockText}
      </p>
    </div>
    {#if !broadcasting}
      <button class="quiet" onclick={() => room.run(() => Service.StartBroadcast())} disabled={devices.length === 0}>Ekranımı yayınla</button>
    {/if}
    {#if locked}
      <button class="unlock" onclick={() => room.run(() => Service.SetLock(Lock.LockOff))}>
        <svg viewBox="0 0 24 24" aria-hidden="true"><rect x="5" y="10.5" width="14" height="10" rx="2" /><path d="M8 10.5V7a4 4 0 0 1 7.7-1.5" /></svg>
        Kilidi aç
      </button>
    {:else}
      <button class="quiet" onclick={() => room.run(() => Service.SetLock(Lock.LockScreen))} disabled={devices.length === 0}
        title="Öğrencilerin ekranı kapanır, klavye ve fareleri çalışmaz">Ekranları kilitle</button>
      <button class="quiet" onclick={() => room.run(() => Service.SetLock(Lock.LockInput))} disabled={devices.length === 0}
        title="Öğrenciler ekranlarını görür ama klavye ve fareleri çalışmaz">Klavye ve fareyi kilitle</button>
    {/if}
    <button class="lesson-button" onclick={toggleLesson} disabled={busy || (!lesson && devices.length === 0)}>
      {lesson ? "Dersi bitir" : "Dersi başlat"}
    </button>
  </header>

  <nav aria-label="Araçlar">
    <button class="send" onclick={onboard}>
      <svg viewBox="0 0 24 24" aria-hidden="true"><rect x="3" y="4" width="18" height="12" rx="1" /><path d="M12 16v4M8 20h8M7 12l3-3 2 2 4-4" /></svg>
      Beyaz tahta
    </button>
    <button class="send" onclick={() => (sending = true)} disabled={!files.active && online === 0}>
      <svg viewBox="0 0 24 24" aria-hidden="true"><path d="M6 3.5h8l4 4V20a.5.5 0 0 1-.5.5h-11A.5.5 0 0 1 6 20Z" /><path d="M12 17v-6.5M9.2 13.2 12 10.4l2.8 2.8" /></svg>
      {files.active ? `Dosya gönderiliyor (${files.sent + files.failed}/${files.sent + files.failed + files.sending})` : "Dosya gönder"}
    </button>
    <button class="send" onclick={() => (chatOpen = !chatOpen)} aria-pressed={chatOpen}>
      <svg viewBox="0 0 24 24" aria-hidden="true"><path d="M4 5h16v11H9l-4 4v-4H4Z" /></svg>
      Sohbet{#if waiting > 0}<b class="count" aria-label="{waiting} bekleyen">{waiting}</b>{/if}
    </button>
    <span class="gap"></span>
    <button onclick={() => (adding = "scan")}>Ağı tara</button>
    <button onclick={() => (adding = "address")}>Cihaz ekle</button>
    <button onclick={() => (backingUp = true)} disabled={devices.length === 0}>Yedek al</button>
    <button onclick={() => (showingInfo = true)}>Bilgi</button>
    <button onclick={() => (signingOut = true)} title="Parola yeniden sorulur">Oturumu kapat</button>
  </nav>

  {#if warning}
    <div class="notice" role="status">
      <p>{warning}</p>
      <button onclick={() => (showingInfo = true)}>Bilgi</button>
    </div>
  {/if}
  {#if room.error && !showingInfo}
    <div class="problem" role="alert">
      <p class="error">{room.error}</p>
      <button onclick={() => (room.error = "")}>Kapat</button>
    </div>
  {/if}

  <div class="main">
  {#if devices.length === 0}
    <section class="empty">
      <h2>Henüz öğrenci bilgisayarı yok</h2>
      <p>Ağı tarayıp bağlanacak bilgisayarları seçin veya IP adresiyle ekleyin. Her öğrenci ekranında çıkan soruyu onaylamak yeterlidir.</p>
      <div>
        <button class="primary" onclick={() => (adding = "scan")}>Ağı tara</button>
        <button onclick={() => (adding = "address")}>Cihaz ekle</button>
      </div>
    </section>
  {:else}
    <ul ondrop={drop} ondragover={(e) => dragged && e.preventDefault()}>
      {#each shown as device, index (device.id)}
        <li
          draggable="true"
          class={{ dragged: dragged === device.id }}
          ondragstart={(e) => {
            dragged = device.id;
            e.dataTransfer?.setData("text/plain", device.name);
          }}
          ondragover={(e) => dragOver(e, index)}
          ondragend={dragEnd}
        >
          <DeviceTile
            {device}
            picture={room.pictures[device.id] ?? 0}
            onenlarge={() => room.run(() => Service.Enlarge(device.id))}
            onpresent={() => room.run(() => Service.Present(device.id))}
            ondismiss={() => room.run(() => Service.DismissPresent(device.id))}
            onedit={() => (editingId = device.id)}
            onmove={(step) => moveBy(index, step)}
            onlower={() => room.run(() => Service.LowerHand(device.id))}
            onchat={() => { chatWith = device.id; chatOpen = true; }}
          />
        </li>
      {/each}
    </ul>
  {/if}
  {#if chatOpen && room.state}
    <ChatPanel {room} {devices} bind:student={chatWith} onclose={() => (chatOpen = false)} />
  {/if}
  </div>
</div>

{#if signingOut}
  <SignOut {lesson} onclose={() => (signingOut = false)}
    onconfirm={() => { signingOut = false; void room.run(() => Service.Lock()); }} />
{/if}

{#if adding === "scan"}
  <Scan fingerprint={room.state?.fingerprint ?? ""} onclose={() => (adding = "")} />
{:else if adding === "address"}
  <AddByAddress onclose={() => (adding = "")} />
{/if}
{#if showingInfo}
  <Info {room} onclose={() => (showingInfo = false)} />
{/if}
{#if backingUp}
  <Backup onclose={() => (backingUp = false)} devPassword={room.state?.devPassword ?? ""} />
{/if}
{#if sending}
  <SendFiles {files} {online} onclose={() => (sending = false)} />
{/if}
{#if editing && !removing}
  <DeviceEdit
    device={editing}
    error={room.error}
    onrename={(name) => room.run(() => Service.RenameDevice(editing.id, name))}
    onremove={() => (removing = editing)}
    onclose={() => (editingId = "")}
  />
{/if}
{#if removing}
  <RemoveDevice name={removing.name} onclose={() => (removing = undefined)} onconfirm={remove} />
{/if}

<style>
  .lab { height: 100%; display: flex; flex-direction: column; }
  header {
    display: flex;
    align-items: center;
    gap: 0.75rem;
    padding: 1rem 1.5rem;
    background: var(--board);
    color: #fff;
    border-bottom: 5px solid var(--board-deep);
  }
  header.lesson { border-bottom-color: var(--chalk); }
  header div { flex: 1; min-width: 0; }
  header p { opacity: 0.85; }
  time { font-variant-numeric: tabular-nums; font-weight: 400; margin-left: 0.4rem; }
  .quiet { background: transparent; border-color: rgb(255 255 255 / 0.45); color: #fff; }
  .quiet:hover { border-color: #fff; }
  .lesson-button { min-width: 8.5rem; border-color: #fff; color: var(--board-deep); font-weight: 650; }
  .lesson .lesson-button { background: var(--chalk); border-color: var(--chalk); color: var(--ink); }
  header.locked { border-bottom-color: var(--chalk); }
  .unlock { display: flex; align-items: center; gap: 0.4rem; background: var(--chalk); border-color: var(--chalk); color: var(--ink); font-weight: 650; }
  .unlock svg { width: 1.1rem; fill: none; stroke: currentColor; stroke-width: 2; stroke-linecap: round; stroke-linejoin: round; }

  nav { display: flex; gap: 0.4rem; padding: 0.5rem 1.5rem; border-bottom: 1px solid var(--line); background: #fff; }
  nav button { padding: 0.25rem 0.7rem; border-color: transparent; background: none; color: var(--board); font-weight: 600; }
  nav button:hover:not(:disabled) { border-color: var(--line); }
  nav .gap { flex: 1; }
  nav [aria-pressed="true"] { border-color: var(--line); background: #eef2ef; }
  .count { min-width: 1.3rem; padding: 0 0.35rem; border-radius: 999px; background: var(--chalk); color: var(--ink); font-size: 0.75rem; text-align: center; }
  .main { flex: 1; min-height: 0; display: flex; }
  .main > :global(:first-child) { flex: 1; min-width: 0; }
  .send { display: flex; align-items: center; gap: 0.4rem; }
  .send svg { width: 1.15rem; fill: none; stroke: currentColor; stroke-width: 1.8; stroke-linecap: round; stroke-linejoin: round; }

  .notice { display: flex; align-items: center; justify-content: space-between; gap: 1rem; padding: 0.6rem 1.5rem; background: #f6ecc8; }
  .problem { display: flex; align-items: center; justify-content: space-between; gap: 1rem; padding: 0.6rem 1.5rem; background: #f7e3e0; }
  .empty { margin: auto; display: grid; justify-items: center; gap: 0.6rem; padding: 2rem; text-align: center; }
  .empty p { max-width: 34rem; }
  .empty div { display: flex; gap: 0.5rem; margin-top: 0.5rem; }

  ul {
    flex: 1;
    margin: 0;
    padding: 1.25rem 1.5rem;
    overflow: auto;
    list-style: none;
    display: grid;
    grid-template-columns: repeat(auto-fill, minmax(15rem, 1fr));
    align-content: start;
    gap: 1.25rem 1rem;
  }
  li { cursor: grab; }
  li.dragged { opacity: 0.4; }
</style>
