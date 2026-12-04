import { render, screen } from "@testing-library/react";
import { Markdown, safeHref } from "./markdown";

const show = (source: string) => render(<Markdown source={source} />).container;

describe("safeHref", () => {
  it.each([
    ["https://example.com/a?b=1", "https://example.com/a?b=1"],
    ["http://example.com", "http://example.com/"],
    ["mailto:ops@example.com", "mailto:ops@example.com"],
  ])("keeps %s", (raw, href) => expect(safeHref(raw)).toBe(href));

  it.each([
    "javascript:alert(1)",
    "JaVaScRiPt:alert(1)",
    " javascript:alert(1)",
    "java\tscript:alert(1)",
    "data:text/html,<script>alert(1)</script>",
    "vbscript:msgbox",
    "file:///etc/passwd",
    "/relative/path",
    "//evil.example.com",
    "javascript&#58;alert(1)",
  ])("refuses %s", (raw) => expect(safeHref(raw)).toBeNull());
});

describe("Markdown", () => {
  it("renders headings, lists, emphasis, code and safe links", () => {
    show(
      [
        "# Summary",
        "",
        "The **API** was *slow* for `12 min`.",
        "",
        "- first",
        "- second",
        "",
        "1. one",
        "2. two",
        "",
        "> quoted",
        "",
        "```",
        "SELECT 1;",
        "```",
        "",
        "See [the runbook](https://example.com/rb) or <mailto:ops@example.com>.",
      ].join("\n"),
    );
    expect(screen.getByRole("heading", { level: 3, name: "Summary" })).toBeInTheDocument();
    expect(screen.getByText("API").tagName).toBe("STRONG");
    expect(screen.getByText("slow").tagName).toBe("EM");
    expect(screen.getByText("12 min").tagName).toBe("CODE");
    expect(screen.getAllByRole("list")).toHaveLength(2);
    expect(screen.getAllByRole("listitem")).toHaveLength(4);
    expect(screen.getByText("SELECT 1;").closest("pre")).not.toBeNull();
    expect(screen.getByRole("link", { name: "the runbook" })).toHaveAttribute(
      "href",
      "https://example.com/rb",
    );
    expect(screen.getByRole("link", { name: "mailto:ops@example.com" })).toHaveAttribute(
      "rel",
      "noopener noreferrer",
    );
  });

  it("shows raw HTML as text and runs nothing", () => {
    const container = show(
      '<script>window.pwned = 1</script>\n\n<img src=x onerror="alert(1)">\n\n<a href="javascript:alert(1)">x</a>',
    );
    expect(container.querySelector("script, img, iframe")).toBeNull();
    expect(container.querySelector("[onerror]")).toBeNull();
    expect(screen.queryByRole("link")).toBeNull();
    expect(container).toHaveTextContent("<script>window.pwned = 1</script>");
    expect((window as unknown as { pwned?: number }).pwned).toBeUndefined();
  });

  it("keeps a link with a forbidden target as plain text", () => {
    const container = show(
      "[click](javascript:alert(1)) [data](data:text/html,x) [rel](/admin) <javascript:alert(1)>",
    );
    expect(screen.queryByRole("link")).toBeNull();
    expect(container).toHaveTextContent("[click](javascript:alert(1))");
    expect(container).toHaveTextContent("[rel](/admin)");
  });

  it("escapes markup inside link text and code", () => {
    const container = show("[<b>bold</b>](https://example.com) `<i>x</i>`");
    expect(container.querySelector("b, i")).toBeNull();
    expect(screen.getByRole("link")).toHaveTextContent("<b>bold</b>");
  });

  it("renders nothing for an empty text", () => {
    expect(show("").textContent).toBe("");
  });
});
