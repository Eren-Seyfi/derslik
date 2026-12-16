<script lang="ts">
  import Dialog from "../shared/Dialog.svelte";

  let { name, onclose, onconfirm }: { name: string; onclose: () => void; onconfirm: () => void } = $props();
</script>

<Dialog title={`${name} silinsin mi?`} {onclose}>
  <p>Bağlantısı hemen kesilir. Yeniden eklemek için o bilgisayarda eşleştirme ekranını açmanız gerekir.</p>
  <div>
    <button onclick={onclose}>Vazgeç</button>
    <button class="danger" onclick={onconfirm}>Cihazı sil</button>
  </div>
</Dialog>

<style>
  p { margin: 0.5rem 0 1.25rem; }
  div { display: flex; justify-content: flex-end; gap: 0.5rem; }
</style>
