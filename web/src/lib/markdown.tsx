import type { ReactNode } from "react";

/*
 * A small Markdown renderer for postmortems and timeline text. It builds React elements, never
 * HTML strings, so raw HTML in the source is shown as text and nothing can run. Supported: headings,
 * paragraphs, bullet and numbered lists, block quotes, fenced code, rules, `code`, **bold**,
 * *italic*, [links](https://…) and <https://…>. Links keep only http, https and mailto; any other
 * target is shown as plain text.
 */

const SAFE_PROTOCOLS = new Set(["http:", "https:", "mailto:"]);

/** The link target when it is an absolute http, https or mailto URL, otherwise null. */
export function safeHref(raw: string): string | null {
  let url: URL;
  try {
    url = new URL(raw.trim());
  } catch {
    return null;
  }
  return SAFE_PROTOCOLS.has(url.protocol) ? url.href : null;
}

const INLINE =
  /`([^`]+)`|\*\*([^*]+)\*\*|\*([^*\s][^*]*)\*|_([^_\s][^_]*)_|\[([^\]]+)\]\(([^)\s]+)\)|<((?:https?|mailto):[^>\s]+)>/g;

function inline(text: string, key: string): ReactNode[] {
  const out: ReactNode[] = [];
  let last = 0;
  let n = 0;
  for (const m of text.matchAll(INLINE)) {
    if (m.index > last) out.push(text.slice(last, m.index));
    const k = `${key}.${n++}`;
    const [whole, code, bold, em1, em2, linkText, linkHref, auto] = m;
    if (code !== undefined) {
      out.push(
        <code key={k} className="bg-muted px-1 font-mono text-mono">
          {code}
        </code>,
      );
    } else if (bold !== undefined) {
      out.push(<strong key={k}>{inline(bold, k)}</strong>);
    } else if (em1 !== undefined || em2 !== undefined) {
      out.push(<em key={k}>{inline((em1 ?? em2)!, k)}</em>);
    } else {
      const label = linkText ?? auto!;
      const href = safeHref(linkHref ?? auto!);
      out.push(
        href ? (
          <a key={k} href={href} rel="noopener noreferrer" className="underline">
            {linkText !== undefined ? inline(label, k) : label}
          </a>
        ) : (
          <span key={k}>{whole}</span>
        ),
      );
    }
    last = m.index + whole.length;
  }
  if (last < text.length) out.push(text.slice(last));
  return out;
}

const HEADING = /^(#{1,6})\s+(.*?)\s*#*\s*$/;
const BULLET = /^\s*[-*+]\s+(.*)$/;
const NUMBERED = /^\s*\d{1,9}[.)]\s+(.*)$/;
const QUOTE = /^\s*>\s?(.*)$/;
const RULE = /^\s*([-*_])(\s*\1){2,}\s*$/;
const FENCE = /^\s*```/;

const HEADING_CLASS = [
  "text-lead font-semibold",
  "text-body font-semibold",
  "text-body font-medium",
];

/** Markdown source as React elements. */
export function renderMarkdown(source: string): ReactNode {
  const lines = source.replaceAll("\r\n", "\n").split("\n");
  const blocks: ReactNode[] = [];
  let i = 0;
  const key = () => `b${blocks.length}`;
  while (i < lines.length) {
    const line = lines[i]!;
    if (line.trim() === "") {
      i++;
    } else if (FENCE.test(line)) {
      const body: string[] = [];
      i++;
      while (i < lines.length && !FENCE.test(lines[i]!)) body.push(lines[i++]!);
      i++;
      blocks.push(
        <pre key={key()} className="overflow-x-auto bg-muted p-3 font-mono text-mono">
          <code>{body.join("\n")}</code>
        </pre>,
      );
    } else if (HEADING.test(line)) {
      const [, hashes, text] = HEADING.exec(line)!;
      // Headings sit below the page's own h1 and section h2.
      const level = Math.min(hashes!.length + 2, 6);
      const Tag = `h${level}` as "h3" | "h4" | "h5" | "h6";
      blocks.push(
        <Tag key={key()} className={HEADING_CLASS[Math.min(hashes!.length - 1, 2)]}>
          {inline(text!, key())}
        </Tag>,
      );
      i++;
    } else if (RULE.test(line)) {
      blocks.push(<hr key={key()} className="border-border-faint" />);
      i++;
    } else if (BULLET.test(line) || NUMBERED.test(line)) {
      const ordered = NUMBERED.test(line) && !BULLET.test(line);
      const pattern = ordered ? NUMBERED : BULLET;
      const items: string[] = [];
      while (i < lines.length && pattern.test(lines[i]!))
        items.push(pattern.exec(lines[i++]!)![1]!);
      const k = key();
      const children = items.map((item, n) => <li key={n}>{inline(item, `${k}.${n}`)}</li>);
      blocks.push(
        ordered ? (
          <ol key={k} className="list-decimal pl-6">
            {children}
          </ol>
        ) : (
          <ul key={k} className="list-disc pl-6">
            {children}
          </ul>
        ),
      );
    } else if (QUOTE.test(line)) {
      const quoted: string[] = [];
      while (i < lines.length && QUOTE.test(lines[i]!)) quoted.push(QUOTE.exec(lines[i++]!)![1]!);
      blocks.push(
        <blockquote key={key()} className="border-l-2 border-border pl-3 text-muted-foreground">
          {inline(quoted.join(" "), key())}
        </blockquote>,
      );
    } else {
      const para: string[] = [];
      while (
        i < lines.length &&
        lines[i]!.trim() !== "" &&
        ![FENCE, HEADING, BULLET, NUMBERED, QUOTE, RULE].some((p) => p.test(lines[i]!))
      ) {
        para.push(lines[i++]!.trim());
      }
      blocks.push(<p key={key()}>{inline(para.join(" "), key())}</p>);
    }
  }
  return blocks;
}

/** Rendered Markdown in the page's text style. */
export function Markdown({ source }: { source: string }) {
  return (
    <div className="flex min-w-0 flex-col gap-2.5 [overflow-wrap:anywhere]">
      {renderMarkdown(source)}
    </div>
  );
}
