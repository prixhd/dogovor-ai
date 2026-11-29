/** Article helpers: Markdown toolbar edits, addresses, search-engine markup. */

export type Heading = { id: string; text: string; level: number };
export type ArticleCard = { slug: string; title: string; description: string; cover: string; tags: string[]; publishedAt?: string };

export type FormatKind = "bold" | "h2" | "h3" | "ul" | "ol" | "quote" | "link" | "image";

type Edit = { text: string; start: number; end: number };

/**
 * Applies a toolbar action to a textarea value: inline actions wrap the
 * selection, block actions prefix every selected line. Returns the new text
 * and the selection to restore.
 */
export function wrapSelection(text: string, start: number, end: number, kind: FormatKind, url = ""): Edit {
  const sel = text.slice(start, end);
  const put = (insert: string, selStart: number, selEnd: number): Edit => ({
    text: text.slice(0, start) + insert + text.slice(end),
    start: start + selStart,
    end: start + selEnd,
  });
  switch (kind) {
    case "bold": {
      const inner = sel || "текст";
      return put(`**${inner}**`, 2, 2 + inner.length);
    }
    case "link": {
      const label = sel || "текст ссылки";
      const insert = `[${label}](https://)`;
      return put(insert, label.length + 3, insert.length - 1);
    }
    case "image": {
      // Insert after the selection: the selected text stays.
      const insert = `![описание](${url})`;
      return { text: text.slice(0, end) + insert + text.slice(end), start: end + 2, end: end + 10 };
    }
  }
  // Block actions work on whole lines.
  // lastIndexOf with -1 searches from 0, so the very first line is special.
  const lineStart = start === 0 ? 0 : text.lastIndexOf("\n", start - 1) + 1;
  const nl = text.indexOf("\n", Math.max(end, start));
  const lineEnd = end > start && text[end - 1] === "\n" ? end - 1 : nl === -1 ? text.length : nl;
  const lines = text.slice(lineStart, lineEnd).split("\n");
  const prefix = (i: number) => ({ h2: "## ", h3: "### ", ul: "- ", ol: `${i + 1}. `, quote: "> " })[kind as "h2"];
  const block = lines.map((l, i) => prefix(i) + l.replace(/^(#{1,6} |[-*] |\d+\. |> )/, "")).join("\n");
  return { text: text.slice(0, lineStart) + block + text.slice(lineEnd), start: lineStart, end: lineStart + block.length };
}

const translit: Record<string, string> = {
  а: "a", б: "b", в: "v", г: "g", д: "d", е: "e", ё: "e", ж: "zh", з: "z", и: "i", й: "y", к: "k", л: "l", м: "m", н: "n", о: "o", п: "p",
  р: "r", с: "s", т: "t", у: "u", ф: "f", х: "h", ц: "ts", ч: "ch", ш: "sh", щ: "sch", ъ: "", ы: "y", ь: "", э: "e", ю: "yu", я: "ya",
};

/** An article address from its title: «Как составить договор» → «kak-sostavit-dogovor». */
export function slugify(title: string): string {
  const s = [...title.toLowerCase()].map((c) => (c in translit ? translit[c] : /[a-z0-9]/.test(c) ? c : "-")).join("");
  const out = s.replace(/-+/g, "-").replace(/^-|-$/g, "");
  return out.length <= 80 ? out : out.slice(0, 80).replace(/-[^-]*$/, "");
}

/** schema.org Article for the article page. */
export function articleJsonLd(a: { title: string; description: string; cover: string; publishedAt?: string; updatedAt: string; authorName: string }, url: string, base: string) {
  return {
    "@context": "https://schema.org",
    "@type": "Article",
    headline: a.title,
    description: a.description,
    ...(a.cover ? { image: [new URL(a.cover, base).toString()] } : {}),
    ...(a.publishedAt ? { datePublished: a.publishedAt } : {}),
    dateModified: a.updatedAt,
    ...(a.authorName ? { author: { "@type": "Person", name: a.authorName } } : {}),
    mainEntityOfPage: url,
    publisher: { "@type": "Organization", name: "договор.ai" },
  };
}
