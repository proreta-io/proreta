import type { ReactNode } from "react";
import ReactMarkdown, { type Components } from "react-markdown";
import remarkGfm from "remark-gfm";
import { Table, Td, Th } from "../components/ui";

/*
 * GitHub Flavored Markdown for postmortems, incident text and timeline entries. react-markdown
 * builds React elements, never HTML strings, and raw HTML in the source is shown as text, so
 * nothing in the source can run. Supported: headings, paragraphs, bullet, numbered and nested
 * lists, task lists, tables, block quotes, fenced and inline code, bold, italic, strikethrough,
 * rules, [links](https://…) and autolinks. Links keep only http, https and mailto; any other
 * target is shown as plain text. Images are not loaded, only their alt text is shown.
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

const HEADING_CLASS = [
  "text-lead font-semibold",
  "text-body font-semibold",
  "text-body font-medium",
];

// Headings sit below the page's own h1 and section h2.
const heading = (n: number) => {
  const Tag = `h${Math.min(n + 2, 6)}` as "h3" | "h4" | "h5" | "h6";
  const className = HEADING_CLASS[Math.min(n - 1, 2)];
  return function Heading({ children }: { children?: ReactNode }) {
    return <Tag className={className}>{children}</Tag>;
  };
};

const components: Components = {
  h1: heading(1),
  h2: heading(2),
  h3: heading(3),
  h4: heading(4),
  h5: heading(5),
  h6: heading(6),
  a: ({ href, children }) => {
    const safe = href ? safeHref(href) : null;
    return safe ? (
      <a href={safe} rel="noopener noreferrer" className="underline">
        {children}
      </a>
    ) : (
      <span>{children}</span>
    );
  },
  img: ({ alt }) => <span>{alt}</span>,
  ul: ({ children, className }) => (
    <ul className={className?.includes("contains-task-list") ? "pl-1" : "list-disc pl-6"}>
      {children}
    </ul>
  ),
  ol: ({ children }) => <ol className="list-decimal pl-6">{children}</ol>,
  li: ({ children, className }) => (
    <li className={className?.includes("task-list-item") ? "list-none" : undefined}>{children}</li>
  ),
  // A task list item: the box is a read-only marker, not a control.
  input: ({ checked }) => (
    <span role="checkbox" aria-checked={!!checked} aria-readonly className="mr-2 font-mono">
      {checked ? "[x]" : "[ ]"}
    </span>
  ),
  blockquote: ({ children }) => (
    <blockquote className="border-l-2 border-border pl-3 text-muted-foreground">
      {children}
    </blockquote>
  ),
  hr: () => <hr className="border-border-faint" />,
  pre: ({ children }) => (
    <pre className="overflow-x-auto bg-muted p-3 font-mono text-mono">{children}</pre>
  ),
  code: ({ className, children }) =>
    className?.startsWith("language-") ||
    (typeof children === "string" && children.includes("\n")) ? (
      <code>{children}</code>
    ) : (
      <code className="bg-muted px-1 font-mono text-mono">{children}</code>
    ),
  table: ({ children }) => <Table>{children}</Table>,
  th: ({ children, style }) => <Th style={style}>{children}</Th>,
  td: ({ children, style }) => <Td style={style}>{children}</Td>,
};

const REMARK_PLUGINS = [remarkGfm];

// Any URL that safeHref refuses becomes "", which the link component shows as plain text.
const urlTransform = (url: string) => safeHref(url) ?? "";

/** Rendered Markdown in the page's text style. */
export function Markdown({ source }: { source: string }) {
  return (
    <div className="flex min-w-0 flex-col gap-2.5 [overflow-wrap:anywhere]">
      <ReactMarkdown
        remarkPlugins={REMARK_PLUGINS}
        components={components}
        urlTransform={urlTransform}
      >
        {source}
      </ReactMarkdown>
    </div>
  );
}
