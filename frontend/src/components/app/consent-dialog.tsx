"use client";

import { useState } from "react";
import { Button } from "@/components/ui/button";
import { Dialog, DialogContent, DialogDescription, DialogFooter, DialogHeader, DialogTitle } from "@/components/ui/dialog";

interface ConsentDialogProps {
  open: boolean;
  notice: string;
  onAccept: () => Promise<void>;
  onClose: () => void;
}

/** Shows the privacy notice that applies right now; agreeing is recorded against exactly this text. */
export function ConsentDialog({ open, notice, onAccept, onClose }: ConsentDialogProps) {
  const [busy, setBusy] = useState(false);

  const accept = async () => {
    setBusy(true);
    try {
      await onAccept();
    } finally {
      setBusy(false);
    }
  };

  return (
    <Dialog open={open} onOpenChange={(o) => !busy && !o && onClose()}>
      <DialogContent className="max-w-lg">
        <DialogHeader>
          <DialogTitle>Pemberitahuan privasi absen</DialogTitle>
          <DialogDescription>Baca dengan seksama. Anda baru dapat absen setelah menyetujui.</DialogDescription>
        </DialogHeader>
        <div className="max-h-[50vh] overflow-y-auto whitespace-pre-line rounded-lg border border-border bg-muted/50 p-3.5 text-sm text-foreground">{notice}</div>
        <DialogFooter>
          <Button type="button" variant="outline" onClick={onClose} disabled={busy}>Nanti</Button>
          <Button type="button" onClick={accept} disabled={busy}>{busy ? "Menyimpan..." : "Saya setuju"}</Button>
        </DialogFooter>
      </DialogContent>
    </Dialog>
  );
}
