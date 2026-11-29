"use client";

import { useCallback, useEffect, useRef, useState } from "react";
import { Camera, RotateCcw } from "lucide-react";
import { Button } from "@/components/ui/button";
import { cameraFailureOf, cameraFailureText, scaledSize, SELFIE_TARGET_BYTES, type CameraFailure } from "@/lib/attendance-evidence";

const QUALITIES = [0.8, 0.7, 0.6, 0.5, 0.4, 0.3];

function toJpeg(canvas: HTMLCanvasElement, quality: number): Promise<Blob | null> {
  return new Promise((resolve) => canvas.toBlob(resolve, "image/jpeg", quality));
}

async function compress(canvas: HTMLCanvasElement): Promise<Blob | null> {
  let last: Blob | null = null;
  for (const q of QUALITIES) {
    last = await toJpeg(canvas, q);
    if (last && last.size <= SELFIE_TARGET_BYTES) return last;
  }
  return last;
}

interface SelfieCaptureProps {
  required: boolean;
  onChange: (photo: Blob | null) => void;
  disabled?: boolean;
}

/** Live camera only (no file picker). Nothing leaves the device here: the photo is uploaded when the employee presses absen. */
export function SelfieCapture({ required, onChange, disabled }: SelfieCaptureProps) {
  const video = useRef<HTMLVideoElement>(null);
  const stream = useRef<MediaStream | null>(null);
  const [phase, setPhase] = useState<"idle" | "live" | "taken">("idle");
  const [preview, setPreview] = useState<string | null>(null);
  const [failure, setFailure] = useState<CameraFailure | null>(null);

  const stop = useCallback(() => {
    stream.current?.getTracks().forEach((t) => t.stop());
    stream.current = null;
  }, []);

  useEffect(() => () => stop(), [stop]);
  useEffect(() => () => { if (preview) URL.revokeObjectURL(preview); }, [preview]);

  const open = async () => {
    setFailure(null);
    if (!navigator.mediaDevices?.getUserMedia) return setFailure("unsupported");
    try {
      const s = await navigator.mediaDevices.getUserMedia({ video: { facingMode: "user" }, audio: false });
      stream.current = s;
      setPhase("live");
      requestAnimationFrame(() => {
        if (video.current) {
          video.current.srcObject = s;
          void video.current.play();
        }
      });
    } catch (e) {
      setFailure(cameraFailureOf(e instanceof DOMException ? e.name : undefined));
    }
  };

  const take = async () => {
    const v = video.current;
    if (!v || !v.videoWidth) return;
    const size = scaledSize(v.videoWidth, v.videoHeight);
    const canvas = document.createElement("canvas");
    canvas.width = size.width;
    canvas.height = size.height;
    canvas.getContext("2d")?.drawImage(v, 0, 0, size.width, size.height);
    const blob = await compress(canvas);
    stop();
    if (!blob) return setFailure("failed");
    setPreview(URL.createObjectURL(blob));
    setPhase("taken");
    onChange(blob);
  };

  const retake = () => {
    setPreview(null);
    onChange(null);
    setPhase("idle");
    void open();
  };

  const problem = failure ? cameraFailureText(failure) : null;

  return (
    <div className="space-y-3">
      <p className="text-sm text-muted-foreground">
        {required ? "Foto selfie wajib dilampirkan." : "Foto selfie boleh dilampirkan."} Foto hanya disimpan sebagai bukti untuk ditinjau petugas, tanpa pengenalan wajah.
      </p>
      {phase === "idle" && (
        <Button type="button" variant="outline" className="gap-2 bg-card" onClick={open} disabled={disabled}><Camera className="size-4" /> Buka kamera</Button>
      )}
      {phase === "live" && (
        <div className="space-y-3">
          <video ref={video} playsInline muted aria-label="Pratinjau kamera" className="aspect-[4/3] w-full max-w-sm rounded-lg border border-border bg-muted object-cover" />
          <Button type="button" className="gap-2" onClick={take}><Camera className="size-4" /> Ambil foto</Button>
        </div>
      )}
      {phase === "taken" && preview && (
        <div className="space-y-3">
          {/* eslint-disable-next-line @next/next/no-img-element */}
          <img src={preview} alt="Foto selfie yang akan dilampirkan" className="aspect-[4/3] w-full max-w-sm rounded-lg border border-border object-cover" />
          <Button type="button" variant="outline" className="gap-2 bg-card" onClick={retake} disabled={disabled}><RotateCcw className="size-4" /> Ulangi</Button>
        </div>
      )}
      {problem && (
        <p role="alert" className="rounded-lg border border-destructive/30 bg-destructive/10 px-3.5 py-3 text-sm text-destructive">
          <span className="font-medium">{problem.title}.</span> {problem.steps}
        </p>
      )}
    </div>
  );
}
