<script lang="ts">
  import Dialog from "../shared/Dialog.svelte";

  let { lesson, onclose, onconfirm }: { lesson: boolean; onclose: () => void; onconfirm: () => void } = $props();
</script>

<Dialog title="Oturum kapatılsın mı?" {onclose}>
  <p>
    Program, öğretmen parolası girilene kadar kapanır; bu bilgisayardaki bütün hesaplar için parola unutulur.
    {lesson ? "Ders biter, yayın, kontrol ve kilitler kalkar." : "Yayın, kontrol ve kilitler kalkar."}
    Yedekten geri yüklemek için de oturumu kapatın.
  </p>
  <div>
    <button onclick={onclose}>Vazgeç</button>
    <button class="danger" onclick={onconfirm}>Oturumu kapat</button>
  </div>
</Dialog>

<style>
  p { margin: 0.5rem 0 1.25rem; }
  div { display: flex; justify-content: flex-end; gap: 0.5rem; }
</style>
