// Runs with Node itself: npm test
import assert from "node:assert/strict";
import { test } from "node:test";
import { readNotes } from "./notes.ts";

const t = (text: string) => ({ kind: "text", text });

test("headings, paragraphs and lists", () => {
  assert.deepEqual(readNotes("## Beyaz tahta\nYazı aracı\neklendi.\n\n- bir\n* iki\n\nson"), [
    { kind: "heading", text: [t("Beyaz tahta")] },
    { kind: "paragraph", text: [t("Yazı aracı eklendi.")] },
    { kind: "list", items: [[t("bir")], [t("iki")]] },
    { kind: "paragraph", text: [t("son")] },
  ]);
});

test("bold, code and links inside a line", () => {
  assert.deepEqual(readNotes("**Kaydet** ile `Ctrl+S` [belge](https://x.y) **açık"), [
    {
      kind: "paragraph",
      text: [{ kind: "bold", text: "Kaydet" }, t(" ile "), { kind: "code", text: "Ctrl+S" }, t(" belge **açık")],
    },
  ]);
});

test("tables need their separator line", () => {
  assert.deepEqual(readNotes("| Sistem | Dosya |\n|---|:--:|\n| Windows | `a.exe` |\n\n| yalnız |"), [
    {
      kind: "table",
      head: [[t("Sistem")], [t("Dosya")]],
      rows: [[[t("Windows")], [{ kind: "code", text: "a.exe" }]]],
    },
    { kind: "paragraph", text: [t("| yalnız |")] },
  ]);
});

test("markup is never markup", () => {
  const blocks = readNotes("<img src=x onerror=alert(1)>\r\n<script>x</script>");
  assert.deepEqual(blocks, [{ kind: "paragraph", text: [t("<img src=x onerror=alert(1)> <script>x</script>")] }]);
});

test("nothing gives nothing", () => {
  assert.deepEqual(readNotes(""), []);
  assert.deepEqual(readNotes("\n \n"), []);
});
