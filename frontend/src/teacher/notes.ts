// Release notes come from GitHub, written in a little Markdown. Only headings,
// paragraphs, lists, tables, bold and code are read; everything else stays
// text. The result is only words: it is never put into the page as HTML.

export type Inline = { kind: "text" | "bold" | "code"; text: string };
export type Block =
  | { kind: "heading"; text: Inline[] }
  | { kind: "paragraph"; text: Inline[] }
  | { kind: "list"; items: Inline[][] }
  | { kind: "table"; head: Inline[][]; rows: Inline[][][] };

const heading = /^#{1,6}\s+(.*?)\s*#*\s*$/;
const item = /^\s*[-*+]\s+(.*)$/;
const separator = /^\s*\|?\s*:?-+:?\s*(\|\s*:?-+:?\s*)*\|?\s*$/;
const link = /^\[([^\]]+)\]\(([^)\s]+)\)/;

export function readNotes(notes: string): Block[] {
  const lines = notes.replace(/\r\n?/g, "\n").split("\n");
  const blocks: Block[] = [];
  let paragraph: string[] = [];
  const endParagraph = () => {
    if (paragraph.length) blocks.push({ kind: "paragraph", text: inline(paragraph.join(" ")) });
    paragraph = [];
  };
  for (let i = 0; i < lines.length; i++) {
    const line = lines[i].trim();
    let m: RegExpExecArray | null;
    if (line === "") {
      endParagraph();
    } else if ((m = heading.exec(line))) {
      endParagraph();
      blocks.push({ kind: "heading", text: inline(m[1]) });
    } else if ((m = item.exec(line))) {
      endParagraph();
      const last = blocks.at(-1);
      if (last?.kind === "list" && lines[i - 1]?.trim() !== "") last.items.push(inline(m[1]));
      else blocks.push({ kind: "list", items: [inline(m[1])] });
    } else if (line.startsWith("|") && separator.test(lines[i + 1] ?? "") && lines[i + 1].includes("-")) {
      endParagraph();
      const head = cells(line);
      const rows: Inline[][][] = [];
      for (i += 2; i < lines.length && lines[i].trim().startsWith("|"); i++) rows.push(cells(lines[i]));
      i--;
      blocks.push({ kind: "table", head, rows });
    } else {
      paragraph.push(line);
    }
  }
  endParagraph();
  return blocks;
}

function cells(line: string): Inline[][] {
  return line.trim().replace(/^\|/, "").replace(/\|$/, "").split("|").map((c) => inline(c.trim()));
}

function inline(s: string): Inline[] {
  const out: Inline[] = [];
  const add = (kind: Inline["kind"], text: string) => {
    const last = out.at(-1);
    if (kind === "text" && last?.kind === "text") last.text += text;
    else out.push({ kind, text });
  };
  let i = 0;
  while (i < s.length) {
    if (s.startsWith("**", i)) {
      const end = s.indexOf("**", i + 2);
      if (end > i + 2) {
        add("bold", s.slice(i + 2, end));
        i = end + 2;
        continue;
      }
    } else if (s[i] === "`") {
      const end = s.indexOf("`", i + 1);
      if (end > i + 1) {
        add("code", s.slice(i + 1, end));
        i = end + 1;
        continue;
      }
    } else if (s[i] === "[") {
      const m = link.exec(s.slice(i));
      if (m) {
        add("text", m[1]); // only the words: nothing here opens a page
        i += m[0].length;
        continue;
      }
    }
    add("text", s[i]);
    i++;
  }
  return out;
}
