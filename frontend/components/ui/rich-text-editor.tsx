"use client";

import { useEffect, useRef, useState } from "react";
import {
  BoldIcon,
  BotIcon,
  CodeIcon,
  EyeIcon,
  Heading3Icon,
  ItalicIcon,
  Link2Icon,
  ListIcon,
  ListOrderedIcon,
  MinusIcon,
  PencilIcon,
  QuoteIcon,
  RemoveFormattingIcon,
  SparklesIcon,
  StrikethroughIcon,
  UnderlineIcon,
} from "lucide-react";
import { cn } from "cn";

import { Badge } from "@/components/ui/badge";
import { Button } from "@/components/ui/button";
import { Input } from "@/components/ui/input";
import {
  htmlToDiscordPreview,
  RichTextContent,
} from "@/components/ui/rich-text-content";

const NOTICE_TEMPLATES: { label: string; title?: string; html: string }[] = [
  {
    label: "Jadwal & Room Code",
    html: "<h3>Lobby Match Dibuka</h3><p>Seluruh peserta harap segera masuk ke Room Match Uma Musume:</p><ul><li><strong>Room ID:</strong> <code>#4821</code></li><li><strong>Batas Masuk:</strong> <em>10 menit dari sekarang</em></li><li><strong>Track / Kondisi:</strong> Tokyo 2400m · Turf · Sunny</li></ul><blockquote>Peserta yang terlambat lebih dari 10 menit dianggap WO.</blockquote>",
  },
  {
    label: "Info Check-In",
    html: "<h3>Check-In Resmi Dibuka</h3><p>Silakan buka <strong>My Portal</strong> di OWI dan klik tombol <strong>Check-In Now</strong> untuk mengonfirmasi kehadiran kamu.</p><ul><li>Pastikan <strong>ID Uma</strong> sudah benar</li><li>Pantau channel Discord untuk pembagian room</li></ul>",
  },
  {
    label: "Info Pembayaran",
    html: "<h3>Pengingat Pembayaran Registrasi</h3><p>Bagi peserta berstatus <em>Awaiting Payment</em>, silakan selesaikan pembayaran melalui Midtrans atau upload bukti transfer sebelum batas waktu penutupan registrasi.</p>",
  },
  {
    label: "Hasil Resmi",
    html: "<h3>Hasil Resmi &amp; Klasemen Diperbarui</h3><p>Seluruh hasil race telah diverifikasi oleh Result Verifier. Cek klasemen terbaru dan bracket selanjutnya di halaman resmi turnamen.</p>",
  },
];

export interface RichTextEditorProps {
  id?: string;
  value: string;
  onChange: (html: string) => void;
  placeholder?: string;
  disabled?: boolean;
  previewTitle?: string;
  previewSeverity?: string;
}

export function RichTextEditor({
  id,
  value,
  onChange,
  placeholder = "Tulis pengumuman resmi turnamen di sini...",
  disabled = false,
  previewTitle,
  previewSeverity = "info",
}: RichTextEditorProps) {
  const editorRef = useRef<HTMLDivElement | null>(null);
  const [mode, setMode] = useState<"write" | "preview">("write");
  const [showLinkBox, setShowLinkBox] = useState(false);
  const [linkUrl, setLinkUrl] = useState("https://");
  const [linkText, setLinkText] = useState("");

  // Keep DOM synchronized only when value is changed externally (e.g., cleared after submit or template clicked).
  useEffect(() => {
    const el = editorRef.current;
    if (!el) return;
    if (el.innerHTML !== value) {
      el.innerHTML = value;
    }
  }, [value, mode]);

  function syncFromDom() {
    const el = editorRef.current;
    if (!el) return;
    const raw = el.innerHTML;
    // Normalize empty contentEditable leftovers (<br>, <div><br></div>) to "".
    const textOnly = (el.textContent ?? "").trim();
    if (!textOnly && !raw.includes("<hr")) {
      onChange("");
      return;
    }
    onChange(raw);
  }

  function exec(command: string, arg?: string) {
    if (disabled) return;
    setMode("write");
    editorRef.current?.focus();
    document.execCommand(command, false, arg);
    syncFromDom();
  }

  function insertInlineCode() {
    if (disabled) return;
    setMode("write");
    editorRef.current?.focus();
    const sel = window.getSelection();
    const selectedText = sel && !sel.isCollapsed ? sel.toString() : "Room #0000";
    const escaped = selectedText
      .replace(/&/g, "&amp;")
      .replace(/</g, "&lt;")
      .replace(/>/g, "&gt;");
    document.execCommand("insertHTML", false, `<code>${escaped}</code>&nbsp;`);
    syncFromDom();
  }

  function insertLink() {
    const safeUrl = linkUrl.trim();
    if (!/^https?:\/\//i.test(safeUrl)) return;
    const label = (linkText.trim() || safeUrl)
      .replace(/&/g, "&amp;")
      .replace(/</g, "&lt;")
      .replace(/>/g, "&gt;");
    const hrefAttr = safeUrl.replace(/"/g, "&quot;");
    setMode("write");
    editorRef.current?.focus();
    document.execCommand(
      "insertHTML",
      false,
      `<a href="${hrefAttr}" target="_blank" rel="noopener noreferrer">${label}</a>&nbsp;`,
    );
    syncFromDom();
    setShowLinkBox(false);
    setLinkUrl("https://");
    setLinkText("");
  }

  function applyTemplate(html: string) {
    setMode("write");
    onChange(html);
    if (editorRef.current) {
      editorRef.current.innerHTML = html;
      editorRef.current.focus();
    }
  }

  const plainLength = value.replace(/<[^>]+>/g, "").trim().length;
  const discordPreview = htmlToDiscordPreview(value);

  return (
    <div className="flex flex-col overflow-hidden rounded-lg border border-input bg-background focus-within:ring-2 focus-within:ring-ring/60">
      {/* Top Toolbar */}
      <div className="flex flex-wrap items-center justify-between gap-2 border-b bg-muted/30 px-2 py-1.5">
        <div className="flex flex-wrap items-center gap-0.5">
          <Button
            type="button"
            variant="ghost"
            size="icon-xs"
            disabled={disabled || mode === "preview"}
            title="Heading"
            aria-label="Heading"
            onMouseDown={(e) => e.preventDefault()}
            onClick={() => exec("formatBlock", "H3")}
          >
            <Heading3Icon className="size-3.5" aria-hidden="true" />
          </Button>
          <Button
            type="button"
            variant="ghost"
            size="icon-xs"
            disabled={disabled || mode === "preview"}
            title="Bold (Ctrl+B)"
            aria-label="Bold"
            onMouseDown={(e) => e.preventDefault()}
            onClick={() => exec("bold")}
          >
            <BoldIcon className="size-3.5" aria-hidden="true" />
          </Button>
          <Button
            type="button"
            variant="ghost"
            size="icon-xs"
            disabled={disabled || mode === "preview"}
            title="Italic (Ctrl+I)"
            aria-label="Italic"
            onMouseDown={(e) => e.preventDefault()}
            onClick={() => exec("italic")}
          >
            <ItalicIcon className="size-3.5" aria-hidden="true" />
          </Button>
          <Button
            type="button"
            variant="ghost"
            size="icon-xs"
            disabled={disabled || mode === "preview"}
            title="Underline (Ctrl+U)"
            aria-label="Underline"
            onMouseDown={(e) => e.preventDefault()}
            onClick={() => exec("underline")}
          >
            <UnderlineIcon className="size-3.5" aria-hidden="true" />
          </Button>
          <Button
            type="button"
            variant="ghost"
            size="icon-xs"
            disabled={disabled || mode === "preview"}
            title="Strikethrough"
            aria-label="Strikethrough"
            onMouseDown={(e) => e.preventDefault()}
            onClick={() => exec("strikeThrough")}
          >
            <StrikethroughIcon className="size-3.5" aria-hidden="true" />
          </Button>
          <Button
            type="button"
            variant="ghost"
            size="icon-xs"
            disabled={disabled || mode === "preview"}
            title="Inline Code / Room Code"
            aria-label="Inline code"
            onMouseDown={(e) => e.preventDefault()}
            onClick={insertInlineCode}
          >
            <CodeIcon className="size-3.5" aria-hidden="true" />
          </Button>

          <span className="mx-1 h-4 w-px bg-border" aria-hidden="true" />

          <Button
            type="button"
            variant="ghost"
            size="icon-xs"
            disabled={disabled || mode === "preview"}
            title="Bullet List"
            aria-label="Bullet list"
            onMouseDown={(e) => e.preventDefault()}
            onClick={() => exec("insertUnorderedList")}
          >
            <ListIcon className="size-3.5" aria-hidden="true" />
          </Button>
          <Button
            type="button"
            variant="ghost"
            size="icon-xs"
            disabled={disabled || mode === "preview"}
            title="Numbered List"
            aria-label="Numbered list"
            onMouseDown={(e) => e.preventDefault()}
            onClick={() => exec("insertOrderedList")}
          >
            <ListOrderedIcon className="size-3.5" aria-hidden="true" />
          </Button>
          <Button
            type="button"
            variant="ghost"
            size="icon-xs"
            disabled={disabled || mode === "preview"}
            title="Quote / Callout"
            aria-label="Blockquote"
            onMouseDown={(e) => e.preventDefault()}
            onClick={() => exec("formatBlock", "BLOCKQUOTE")}
          >
            <QuoteIcon className="size-3.5" aria-hidden="true" />
          </Button>
          <Button
            type="button"
            variant="ghost"
            size="icon-xs"
            disabled={disabled || mode === "preview"}
            title="Insert Link"
            aria-label="Insert link"
            onMouseDown={(e) => e.preventDefault()}
            onClick={() => setShowLinkBox((prev) => !prev)}
          >
            <Link2Icon className="size-3.5" aria-hidden="true" />
          </Button>
          <Button
            type="button"
            variant="ghost"
            size="icon-xs"
            disabled={disabled || mode === "preview"}
            title="Horizontal Divider"
            aria-label="Horizontal divider"
            onMouseDown={(e) => e.preventDefault()}
            onClick={() => exec("insertHorizontalRule")}
          >
            <MinusIcon className="size-3.5" aria-hidden="true" />
          </Button>
          <Button
            type="button"
            variant="ghost"
            size="icon-xs"
            disabled={disabled || mode === "preview"}
            title="Clear Formatting"
            aria-label="Clear formatting"
            onMouseDown={(e) => e.preventDefault()}
            onClick={() => exec("removeFormat")}
          >
            <RemoveFormattingIcon className="size-3.5" aria-hidden="true" />
          </Button>
        </div>

        {/* Write / Preview Toggle */}
        <div className="flex items-center rounded-md border bg-background p-0.5">
          <button
            type="button"
            onClick={() => setMode("write")}
            className={cn(
              "inline-flex items-center gap-1 rounded px-2 py-0.5 text-xs font-medium transition-colors",
              mode === "write"
                ? "bg-muted text-foreground"
                : "text-muted-foreground hover:text-foreground",
            )}
          >
            <PencilIcon className="size-3" aria-hidden="true" />
            Write
          </button>
          <button
            type="button"
            onClick={() => setMode("preview")}
            className={cn(
              "inline-flex items-center gap-1 rounded px-2 py-0.5 text-xs font-medium transition-colors",
              mode === "preview"
                ? "bg-muted text-foreground"
                : "text-muted-foreground hover:text-foreground",
            )}
          >
            <EyeIcon className="size-3" aria-hidden="true" />
            Preview
          </button>
        </div>
      </div>

      {/* Inline Insert Link Bar */}
      {showLinkBox && mode === "write" ? (
        <div className="flex flex-wrap items-center gap-2 border-b bg-muted/20 px-2.5 py-2">
          <Input
            type="text"
            value={linkText}
            onChange={(e) => setLinkText(e.target.value)}
            placeholder="Label link (opsional)"
            className="h-7 w-36 text-xs"
          />
          <Input
            type="url"
            value={linkUrl}
            onChange={(e) => setLinkUrl(e.target.value)}
            placeholder="https://..."
            className="h-7 min-w-44 flex-1 text-xs font-mono"
          />
          <Button type="button" size="xs" onClick={insertLink}>
            Insert
          </Button>
          <Button
            type="button"
            size="xs"
            variant="ghost"
            onClick={() => setShowLinkBox(false)}
          >
            Cancel
          </Button>
        </div>
      ) : null}

      {/* Quick Templates Strip */}
      {mode === "write" ? (
        <div className="flex flex-wrap items-center gap-1.5 border-b border-border/50 bg-muted/10 px-2.5 py-1.5 text-[11px]">
          <span className="inline-flex items-center gap-1 font-medium text-muted-foreground">
            <SparklesIcon className="size-3 text-emerald-400" aria-hidden="true" />
            Template:
          </span>
          {NOTICE_TEMPLATES.map((tpl) => (
            <button
              key={tpl.label}
              type="button"
              disabled={disabled}
              onClick={() => applyTemplate(tpl.html)}
              className="rounded-md border border-border/70 bg-background px-2 py-0.5 text-[11px] text-muted-foreground transition-colors hover:border-emerald-500/40 hover:text-foreground disabled:opacity-50"
            >
              {tpl.label}
            </button>
          ))}
        </div>
      ) : null}

      {/* Editor Surface OR Web + Discord Live Preview */}
      {mode === "write" ? (
        <div className="relative">
          {plainLength === 0 ? (
            <span className="pointer-events-none absolute top-3 left-3 text-sm text-muted-foreground/60">
              {placeholder}
            </span>
          ) : null}
          <div
            id={id}
            ref={editorRef}
            contentEditable={!disabled}
            suppressContentEditableWarning
            role="textbox"
            aria-multiline="true"
            aria-label="Announcement rich text editor"
            onInput={syncFromDom}
            onBlur={syncFromDom}
            className="min-h-40 max-h-80 overflow-y-auto px-3 py-2.5 text-sm leading-relaxed text-foreground outline-none [&_a]:text-emerald-400 [&_a]:underline [&_blockquote]:my-2 [&_blockquote]:border-l-2 [&_blockquote]:border-emerald-500/60 [&_blockquote]:bg-emerald-500/5 [&_blockquote]:py-1 [&_blockquote]:pl-3 [&_blockquote]:italic [&_code]:rounded [&_code]:bg-muted [&_code]:px-1.5 [&_code]:py-0.5 [&_code]:font-mono [&_code]:text-xs [&_code]:text-emerald-300 [&_h3]:mt-2 [&_h3]:mb-1 [&_h3]:text-sm [&_h3]:font-semibold [&_hr]:my-2.5 [&_hr]:border-border/70 [&_ol]:my-1.5 [&_ol]:list-decimal [&_ol]:pl-5 [&_p]:mb-1.5 [&_ul]:my-1.5 [&_ul]:list-disc [&_ul]:pl-5"
          />
        </div>
      ) : (
        <div className="flex flex-col gap-3 p-3">
          <div className="rounded-lg border bg-card/60 p-3">
            <div className="mb-2 flex items-center justify-between gap-2">
              <span className="text-xs font-semibold text-foreground">
                {previewTitle?.trim() || "Web Announcement Preview"}
              </span>
              <Badge variant="outline" className="text-[10px] uppercase">
                {previewSeverity}
              </Badge>
            </div>
            {value.trim() ? (
              <RichTextContent content={value} />
            ) : (
              <p className="text-xs text-muted-foreground italic">
                Belum ada isi pengumuman.
              </p>
            )}
          </div>

          <div className="rounded-lg border border-indigo-500/30 bg-indigo-950/20 p-3">
            <div className="mb-1.5 flex items-center gap-1.5 text-xs font-semibold text-indigo-300">
              <BotIcon className="size-3.5" aria-hidden="true" />
              Discord Bot (Mejiro McQueen) Embed Preview
            </div>
            <pre className="whitespace-pre-wrap font-sans text-xs leading-relaxed text-muted-foreground">
              {discordPreview || "Belum ada isi pengumuman."}
            </pre>
          </div>
        </div>
      )}

      {/* Footer Info Bar */}
      <div className="flex items-center justify-between border-t bg-muted/20 px-3 py-1.5 text-[11px] text-muted-foreground">
        <span>
          WYSIWYG aktif · Otomatis diformat rapi untuk Web &amp; Discord Bot
        </span>
        <span className="font-mono tabular-nums">
          {plainLength} teks · {value.length}/16000
        </span>
      </div>
    </div>
  );
}
