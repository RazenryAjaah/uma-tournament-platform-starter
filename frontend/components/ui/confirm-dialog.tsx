"use client";

import { useEffect, useState } from "react";
import { AlertTriangleIcon, ShieldAlertIcon, ShieldCheckIcon } from "lucide-react";

import { Button } from "@/components/ui/button";
import { Input } from "@/components/ui/input";
import { Spinner } from "@/components/ui/spinner";

export interface ConfirmActionDialogProps {
  open: boolean;
  title: string;
  description: string;
  confirmLabel?: string;
  cancelLabel?: string;
  variant?: "default" | "destructive" | "warning";
  requireReason?: boolean;
  reasonLabel?: string;
  reasonPlaceholder?: string;
  initialReason?: string;
  minReasonLength?: number;
  busy?: boolean;
  onConfirm: (reason: string) => void | Promise<void>;
  onClose: () => void;
}

export function ConfirmActionDialog({
  open,
  title,
  description,
  confirmLabel = "Confirm",
  cancelLabel = "Cancel",
  variant = "default",
  requireReason = false,
  reasonLabel = "Reason (recorded in Audit Log)",
  reasonPlaceholder = "Explain why this action is being performed...",
  initialReason = "",
  minReasonLength = 3,
  busy = false,
  onConfirm,
  onClose,
}: ConfirmActionDialogProps) {
  const [reason, setReason] = useState(initialReason);

  useEffect(() => {
    if (open) {
      setReason(initialReason);
    }
  }, [open, initialReason]);

  useEffect(() => {
    if (!open) return;
    function onKeyDown(e: KeyboardEvent) {
      if (e.key === "Escape" && !busy) {
        onClose();
      }
    }
    window.addEventListener("keydown", onKeyDown);
    return () => window.removeEventListener("keydown", onKeyDown);
  }, [open, busy, onClose]);

  if (!open) return null;

  const trimmed = reason.trim();
  const reasonInvalid = requireReason && trimmed.length < minReasonLength;

  return (
    <div
      className="fixed inset-0 z-50 flex items-center justify-center bg-black/70 p-4 backdrop-blur-xs"
      role="dialog"
      aria-modal="true"
      aria-labelledby="confirm-dialog-title"
      onClick={() => {
        if (!busy) onClose();
      }}
    >
      <div
        className="w-full max-w-md rounded-xl border border-border bg-card p-6 text-card-foreground shadow-2xl"
        onClick={(e) => e.stopPropagation()}
      >
        <div className="flex items-start gap-3">
          <div
            className={`mt-0.5 flex size-9 shrink-0 items-center justify-center rounded-lg border ${
              variant === "destructive"
                ? "border-destructive/40 bg-destructive/15 text-destructive"
                : variant === "warning"
                  ? "border-amber-500/40 bg-amber-500/15 text-amber-400"
                  : "border-emerald-500/40 bg-emerald-500/15 text-emerald-400"
            }`}
          >
            {variant === "destructive" ? (
              <ShieldAlertIcon className="size-4" aria-hidden="true" />
            ) : variant === "warning" ? (
              <AlertTriangleIcon className="size-4" aria-hidden="true" />
            ) : (
              <ShieldCheckIcon className="size-4" aria-hidden="true" />
            )}
          </div>
          <div className="flex flex-col gap-1">
            <h2 id="confirm-dialog-title" className="text-base font-semibold">
              {title}
            </h2>
            <p className="text-sm leading-relaxed text-muted-foreground">
              {description}
            </p>
          </div>
        </div>

        {requireReason ? (
          <div className="mt-4 flex flex-col gap-1.5">
            <label
              htmlFor="confirm-dialog-reason"
              className="text-xs font-medium text-foreground"
            >
              {reasonLabel}
            </label>
            <Input
              id="confirm-dialog-reason"
              value={reason}
              onChange={(e) => setReason(e.target.value)}
              placeholder={reasonPlaceholder}
              disabled={busy}
              autoFocus
            />
            {reasonInvalid ? (
              <span className="text-[11px] text-amber-400">
                Minimum {minReasonLength} characters required.
              </span>
            ) : null}
          </div>
        ) : null}

        <div className="mt-6 flex items-center justify-end gap-2">
          <Button
            type="button"
            variant="outline"
            size="sm"
            disabled={busy}
            onClick={onClose}
          >
            {cancelLabel}
          </Button>
          <Button
            type="button"
            variant={variant === "destructive" ? "destructive" : "default"}
            size="sm"
            disabled={busy || reasonInvalid}
            onClick={() => void onConfirm(trimmed)}
          >
            {busy ? <Spinner data-icon="inline-start" /> : null}
            {confirmLabel}
          </Button>
        </div>
      </div>
    </div>
  );
}
