<script lang="ts">
  // Release notes as GitHub has them. readNotes knows a few marks; what it
  // gives is only words, so nothing from GitHub ever becomes markup here.
  import { readNotes, type Inline } from "./notes";

  let { text, title = "", tall = false }: { text: string; title?: string; tall?: boolean } = $props();

  const blocks = $derived(readNotes(text));
</script>

{#snippet words(parts: Inline[])}
  {#each parts as part, i (i)}
    {#if part.kind === "bold"}<strong>{part.text}</strong>
    {:else if part.kind === "code"}<code>{part.text}</code>
    {:else}{part.text}{/if}
  {/each}
{/snippet}

{#if blocks.length}
  {#if title}<h4>{title}</h4>{/if}
  <div class={["notes", { tall }]}>
    {#each blocks as block, i (i)}
      {#if block.kind === "heading"}
        <h5>{@render words(block.text)}</h5>
      {:else if block.kind === "paragraph"}
        <p>{@render words(block.text)}</p>
      {:else if block.kind === "list"}
        <ul>
          {#each block.items as item, j (j)}<li>{@render words(item)}</li>{/each}
        </ul>
      {:else}
        <table>
          <thead>
            <tr>{#each block.head as cell, j (j)}<th>{@render words(cell)}</th>{/each}</tr>
          </thead>
          <tbody>
            {#each block.rows as row, j (j)}
              <tr>{#each row as cell, k (k)}<td>{@render words(cell)}</td>{/each}</tr>
            {/each}
          </tbody>
        </table>
      {/if}
    {/each}
  </div>
{/if}

<style>
  h4 { margin: 0.75rem 0 0.25rem; font-size: 0.85rem; font-weight: 600; color: var(--ink-soft); }
  .notes {
    overflow-wrap: anywhere;
    max-height: 9rem;
    overflow: auto;
    padding: 0.75rem 1rem;
    border: 1px solid var(--line);
    border-radius: 8px;
    background: #fff;
    font-size: 0.88rem;
    line-height: 1.5;
    user-select: text;
  }
  .notes.tall { max-height: min(22rem, 50vh); }
  .notes > :first-child { margin-top: 0; }
  .notes > :last-child { margin-bottom: 0; }
  h5 { margin: 0.9rem 0 0.3rem; font-size: 0.95rem; font-weight: 650; }
  p { margin: 0.45rem 0; }
  ul { margin: 0.45rem 0; padding-left: 1.3rem; }
  li { margin: 0.2rem 0; }
  li::marker { color: var(--board); }
  strong { font-weight: 650; }
  code {
    padding: 0.05rem 0.35rem;
    border-radius: 4px;
    background: #e8ece9;
    font-family: ui-monospace, "Cascadia Mono", Consolas, monospace;
    font-size: 0.82em;
  }
  table { margin: 0.6rem 0; border-collapse: collapse; font-size: 0.85rem; }
  th, td { padding: 0.35rem 0.7rem; border: 1px solid var(--line); text-align: left; vertical-align: top; }
  th { background: #edf1ee; font-weight: 600; }
</style>
