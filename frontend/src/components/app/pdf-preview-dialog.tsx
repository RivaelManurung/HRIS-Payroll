"use client";

import { useRef } from "react";
import { Download, ExternalLink, Printer, X } from "lucide-react";
import { Dialog, DialogContent, DialogDescription, DialogFooter, DialogHeader, DialogTitle } from "@/components/ui/dialog";
import { Button } from "@/components/ui/button";

interface PdfPreviewDialogProps {
  open: boolean;
  onOpenChange: (open: boolean) => void;
  title: string;
  pdfUrl: string | null;
  filename?: string;
  subtitle?: string;
}

export function PdfPreviewDialog({
  open,
  onOpenChange,
  title,
  pdfUrl,
  filename = "dokumen.pdf",
  subtitle = "Hasil pratinjau dokumen resmi",
}: PdfPreviewDialogProps) {
  const iframeRef = useRef<HTMLIFrameElement>(null);

  const handlePrint = () => {
    if (iframeRef.current?.contentWindow) {
      iframeRef.current.contentWindow.print();
    } else if (pdfUrl) {
      window.open(pdfUrl, "_blank");
    }
  };

  const handleDownload = () => {
    if (!pdfUrl) return;
    const a = document.createElement("a");
    a.href = pdfUrl;
    a.download = filename;
    document.body.appendChild(a);
    a.click();
    a.remove();
  };

  const handleOpenNewTab = () => {
    if (pdfUrl) {
      window.open(pdfUrl, "_blank");
    }
  };

  return (
    <Dialog open={open} onOpenChange={onOpenChange}>
      <DialogContent className="max-w-4xl w-[95vw] h-[90vh] flex flex-col p-6 gap-3">
        <DialogHeader className="shrink-0">
          <div className="flex items-center justify-between pr-8">
            <div>
              <DialogTitle className="text-lg font-semibold text-foreground">{title}</DialogTitle>
              <DialogDescription className="text-xs text-muted-foreground mt-0.5">{subtitle}</DialogDescription>
            </div>
          </div>
        </DialogHeader>

        <div className="flex-1 w-full min-h-0 bg-muted rounded-lg border border-border overflow-hidden relative">
          {pdfUrl ? (
            <iframe
              ref={iframeRef}
              src={pdfUrl}
              title={title}
              className="w-full h-full border-0 bg-card"
            />
          ) : (
            <div className="w-full h-full flex items-center justify-center text-sm text-muted-foreground">
              Memuat pratinjau dokumen...
            </div>
          )}
        </div>

        <DialogFooter className="shrink-0 flex sm:justify-between items-center gap-2 pt-2 border-t border-border">
          <div className="text-xs text-muted-foreground hidden sm:block">
            Tekan <kbd className="px-1.5 py-0.5 rounded bg-muted border text-[10px] font-mono">Esc</kbd> untuk menutup
          </div>
          <div className="flex items-center gap-2">
            <Button
              type="button"
              variant="outline"
              size="sm"
              className="h-9 gap-1.5 text-xs bg-card text-foreground"
              onClick={handleOpenNewTab}
              disabled={!pdfUrl}
            >
              <ExternalLink className="size-3.5" /> Buka Tab Baru
            </Button>
            <Button
              type="button"
              variant="outline"
              size="sm"
              className="h-9 gap-1.5 text-xs bg-card text-foreground"
              onClick={handlePrint}
              disabled={!pdfUrl}
            >
              <Printer className="size-3.5" /> Cetak
            </Button>
            <Button
              type="button"
              size="sm"
              className="h-9 gap-1.5 text-xs"
              onClick={handleDownload}
              disabled={!pdfUrl}
            >
              <Download className="size-3.5" /> Unduh PDF
            </Button>
          </div>
        </DialogFooter>
      </DialogContent>
    </Dialog>
  );
}
