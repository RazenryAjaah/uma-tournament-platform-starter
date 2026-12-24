"use client";

import React, { useMemo } from "react";
import { cn } from "cn";

const ALLOWED_TAGS = new Set([
  "p",
  "div",
  "br",
  "strong",
  "b",
  "em",
  "i",
  "u",
  "s",
  "del",
  "strike",
  "code",
  "h1",
  "h2",
  "h3",
  "ul",
  "ol",
  "li",
  "blockquote",
  "hr",
  "a",
  "span",
]);

function isSafeHref(raw: string | null): string | null {
  if (!raw) return null;
  const trimmed = raw.trim();
  if (/^https?:\/\//i.test(trimmed) || /^mailto:/i.test(trimmed)) {
    return trimmed;
  }
  return null;
}

function renderDomNode(node: ChildNode, key: string): React.ReactNode {
  if (node.nodeType === Node.TEXT_NODE) {
    return node.textContent;
  }
  if (node.nodeType !== Node.ELEMENT_NODE) {
    return null;
  }

  const el = node as HTMLElement;
  const tag = el.tagName.toLowerCase();
  const children = Array.from(el.childNodes).map((child, idx) =>
    renderDomNode(child, `${key}-${idx}`),
  );

  if (!ALLOWED_TAGS.has(tag)) {
    return <React.Fragment key={key}>{children}</React.Fragment>;
  }

  switch (tag) {
    case "br":
      return <br key={key} />;
    case "hr":
      return <hr key={key} className="my-2.5 border-border/70" />;
    case "h1":
    case "h2":
    case "h3":
      return (
        <h4
          key={key}
          className="mt-2 mb-1 text-sm font-semibold tracking-tight text-foreground first:mt-0"
        >
          {children}
        </h4>
      );
    case "p":
    case "div":
      return (
        <p key={key} className="mb-1.5 leading-relaxed last:mb-0">
          {children.length > 0 ? children : <br />}
        </p>
      );
    case "strong":
    case "b":
      return (
        <strong key={key} className="font-semibold text-foreground">
          {children}
        </strong>
      );
    case "em":
    case "i":
      return (
        <em key={key} className="italic">
          {children}
        </em>
      );
    case "u":
      return (
        <u key={key} className="underline underline-offset-2">
          {children}
        </u>
      );
    case "s":
    case "del":
    case "strike":
      return (
        <s key={key} className="line-through opacity-80">
          {children}
        </s>
      );
    case "code":
      return (
        <code
          key={key}
          className="rounded bg-muted px-1.5 py-0.5 font-mono text-xs text-emerald-300"
        >
          {children}
        </code>
      );
    case "ul":
      return (
        <ul key={key} className="my-1.5 list-disc space-y-0.5 pl-5">
          {children}
        </ul>
      );
    case "ol":
      return (
        <ol key={key} className="my-1.5 list-decimal space-y-0.5 pl-5">
          {children}
        </ol>
      );
    case "li":
      return (
        <li key={key} className="leading-relaxed">
          {children}
        </li>
      );
    case "blockquote":
      return (
        <blockquote
          key={key}
          className="my-2 border-l-2 border-emerald-500/60 bg-emerald-500/5 py-1 pl-3 text-muted-foreground italic"
        >
          {children}
        </blockquote>
      );
    case "a": {
      const safeHref = isSafeHref(el.getAttribute("href"));
      if (!safeHref) {
        return <React.Fragment key={key}>{children}</React.Fragment>;
      }
      return (
        <a
          key={key}
          href={safeHref}
          target="_blank"
          rel="noopener noreferrer"
          className="font-medium text-emerald-400 underline underline-offset-2 hover:text-emerald-300"
        >
          {children}
        </a>
      );
    }
    default:
      return <span key={key}>{children}</span>;
  }
}

/**
 * Converts WYSIWYG announcement HTML into a preview of the native Discord Markdown
 * that OWI's Discord Bot (Mejiro McQueen) sends to tournament channels.
 */
export function htmlToDiscordPreview(input: string): string {
  const trimmed = input.trim();
  if (!trimmed) return "";
  if (!trimmed.includes("<")) return trimmed;

  return trimmed
    .replace(/<hr\s*\/?>/gi, "\n──────────\n")
    .replace(/<br\s*\/?>/gi, "\n")
    .replace(/<a\s+[^>]*href=["'](https?:\/\/[^"']+)["'][^>]*>(.*?)<\/a>/gi, "[$2]($1)")
    .replace(/<h[1-3][^>]*>(.*?)<\/h[1-3]>/gi, "\n### $1\n")
    .replace(/<(?:strong|b)[^>]*>(.*?)<\/(?:strong|b)>/gi, "**$1**")
    .replace(/<(?:em|i)[^>]*>(.*?)<\/(?:em|i)>/gi, "*$1*")
    .replace(/<u[^>]*>(.*?)<\/u>/gi, "__$1__")
    .replace(/<(?:s|del|strike)[^>]*>(.*?)<\/(?:s|del|strike)>/gi, "~~$1~~")
    .replace(/<code[^>]*>(.*?)<\/code>/gi, "`$1`")
    .replace(/<blockquote[^>]*>(.*?)<\/blockquote>/gi, (_, inner: string) =>
      `\n> ${inner.trim().replace(/\n/g, "\n> ")}\n`,
    )
    .replace(/<li[^>]*>(.*?)<\/li>/gi, "• $1\n")
    .replace(/<\/(?:p|div|ul|ol)>/gi, "\n")
    .replace(/<[^>]+>/g, "")
    .replace(/&nbsp;/g, " ")
    .replace(/&amp;/g, "&")
    .replace(/&lt;/g, "<")
    .replace(/&gt;/g, ">")
    .replace(/&quot;/g, '"')
    .replace(/\n{3,}/g, "\n\n")
    .trim();
}

export interface RichTextContentProps {
  content: string;
  className?: string;
}

/**
 * XSS-safe renderer for WYSIWYG HTML announcements and legacy plain-text notices.
 * Parses allowlisted tags into native React elements without using dangerouslySetInnerHTML.
 */
export function RichTextContent({ content, className }: RichTextContentProps) {
  const hasHtml = /<[a-z][\s\S]*>/i.test(content);

  const rendered = useMemo(() => {
    if (!hasHtml || typeof window === "undefined") {
      return null;
    }
    const parser = new DOMParser();
    const doc = parser.parseFromString(content, "text/html");
    return Array.from(doc.body.childNodes).map((node, idx) =>
      renderDomNode(node, `rt-${idx}`),
    );
  }, [content, hasHtml]);

  if (!hasHtml) {
    return (
      <div className={cn("whitespace-pre-line text-sm text-muted-foreground", className)}>
        {content}
      </div>
    );
  }

  if (rendered === null) {
    // SSR fallback: strip tags cleanly until hydrated on client.
    const plain = htmlToDiscordPreview(content);
    return (
      <div className={cn("whitespace-pre-line text-sm text-muted-foreground", className)}>
        {plain}
      </div>
    );
  }

  return (
    <div className={cn("text-sm text-muted-foreground", className)}>
      {rendered}
    </div>
  );
}
