<script lang="ts">
  // Release notes as GitHub has them: plain text, never markup.
  let { text, title }: { text: string; title: string } = $props();
</script>

{#if text}
  <h4>{title}</h4>
  <div class="notes">{text}</div>
{/if}

<style>
  h4 { margin: 0.75rem 0 0.25rem; font-size: 0.85rem; font-weight: 600; color: var(--ink-soft); }
  .notes {
    white-space: pre-wrap;
    overflow-wrap: anywhere;
    max-height: 9rem;
    overflow: auto;
    padding: 0.5rem 0.65rem;
    border: 1px solid var(--line);
    border-radius: 6px;
    font-size: 0.85rem;
    user-select: text;
  }
</style>
