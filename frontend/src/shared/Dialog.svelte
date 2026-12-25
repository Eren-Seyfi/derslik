<script lang="ts">
  import type { Snippet } from "svelte";

  let {
    title, onclose, children, wide = false, medium = false, header,
  }: { title: string; onclose: () => void; children: Snippet; wide?: boolean; medium?: boolean; header?: Snippet } = $props();

  const id = $props.id();
  // A modal <dialog> keeps focus inside and closes with Escape by itself. It
  // starts on the element marked data-start, if there is one.
  const open = (node: HTMLDialogElement) => {
    node.showModal();
    node.querySelector<HTMLElement>("[data-start]")?.focus();
  };
</script>

<dialog {@attach open} {onclose} aria-labelledby={header ? undefined : id} aria-label={header ? title : undefined} class={{ wide, medium }}>
  {#if header}
    {@render header()}
  {:else}
    <h2 {id}>{title}</h2>
  {/if}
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
  dialog.medium { width: min(38rem, calc(100vw - 2rem)); }
  dialog.wide { width: min(60rem, calc(100vw - 2rem)); }
  dialog::backdrop { background: rgb(24 35 31 / 0.55); }
</style>
