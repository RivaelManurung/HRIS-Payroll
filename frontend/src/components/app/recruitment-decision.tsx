"use client";

import { useState } from "react";
import { post } from "@/lib/use-list";
import { Field } from "@/components/app/forms/form-parts";
import { Button } from "@/components/ui/button";
import { Dialog, DialogContent, DialogDescription, DialogFooter, DialogHeader, DialogTitle } from "@/components/ui/dialog";
import { Textarea } from "@/components/ui/textarea";

export const MIN_REASON = 10;
export const MAX_REASON = 500;

export function reasonHint(text: string): string {
  const n = text.trim().length;
  return n < MIN_REASON ? `Minimal ${MIN_REASON} karakter (${n} / ${MIN_REASON}).` : `${text.length} / ${MAX_REASON}`;
}

interface ReasonActionProps {
  id: string;
  title: string;
  label: string;
  description: string;
  confirmTitle: string;
  confirmText: string;
  confirmLabel: string;
  endpoint: string;
  /** Builds the request body from the reason. */
  body: (reason: string) => unknown;
  onDone: () => void;
  tone?: "danger" | "neutral";
}

/** A decision that is hard to undo: a written reason is mandatory, and a confirmation states the consequence before anything is sent. */
export function ReasonAction({ id, title, label, description, confirmTitle, confirmText, confirmLabel, endpoint, body, onDone, tone = "danger" }: ReasonActionProps) {
  const [reason, setReason] = useState("");
  const [open, setOpen] = useState(false);
  const [busy, setBusy] = useState(false);
  const valid = reason.trim().length >= MIN_REASON;

  const run = async () => {
    setBusy(true);
    const ok = await post(endpoint, body(reason.trim()));
    setBusy(false);
    setOpen(false);
    if (ok) {
      setReason("");
      onDone();
    }
  };

  return (
    <div className="space-y-3">
      <Field id={`${id}-reason`} label={title} hint={`${description} ${reasonHint(reason)}`}>
        <Textarea id={`${id}-reason`} maxLength={MAX_REASON} value={reason} onChange={(e) => setReason(e.target.value)} />
      </Field>
      <Button variant="outline" disabled={!valid} onClick={() => setOpen(true)} className={tone === "danger" ? "bg-card text-destructive border-destructive/30 hover:bg-destructive/10" : "bg-card"}>{label}</Button>
      <Dialog open={open} onOpenChange={setOpen}>
        <DialogContent>
          <DialogHeader>
            <DialogTitle>{confirmTitle}</DialogTitle>
            <DialogDescription>{confirmText}</DialogDescription>
          </DialogHeader>
          <DialogFooter>
            <Button variant="outline" onClick={() => setOpen(false)}>Kembali</Button>
            <Button disabled={busy} onClick={run} className="bg-destructive hover:bg-destructive/90 text-white">{confirmLabel}</Button>
          </DialogFooter>
        </DialogContent>
      </Dialog>
    </div>
  );
}
