<script lang="ts">
  import type { Snippet } from "svelte";

  let { title, onclose, children, wide = false }: { title: string; onclose: () => void; children: Snippet; wide?: boolean } = $props();

  const id = $props.id();
  // A modal <dialog> keeps focus inside and closes with Escape by itself.
  const open = (node: HTMLDialogElement) => node.showModal();
</script>

<dialog {@attach open} {onclose} aria-labelledby={id} class={{ wide }}>
  <h2 {id}>{title}</h2>
  {@render children()}
</dialog>

<style>
  dialog {
    width: min(30rem, calc(100vw - 2rem));
    max-height: calc(100vh - 2rem);
    overflow: auto;
    padding: 1.5rem;
    border: none;
    border-radius: 10px;
    background: var(--wall);
    color: inherit;
  }
  dialog.wide { width: min(60rem, calc(100vw - 2rem)); }
  dialog::backdrop { background: rgb(24 35 31 / 0.55); }
</style>
