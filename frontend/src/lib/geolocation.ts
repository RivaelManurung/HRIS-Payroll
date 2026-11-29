import { geoFailureOf, type GeoFailure, type Position } from "./attendance-evidence";

export class GeoError extends Error {
  constructor(readonly kind: GeoFailure) {
    super(kind);
  }
}

const GEO_TIMEOUT_MS = 10_000;

/** One high-accuracy reading, asked for only when the clock screen needs it. */
export function readPosition(): Promise<Position> {
  return new Promise((resolve, reject) => {
    if (typeof navigator === "undefined" || !navigator.geolocation) return reject(new GeoError("unsupported"));
    navigator.geolocation.getCurrentPosition(
      (p) => resolve({ latitude: p.coords.latitude, longitude: p.coords.longitude, accuracy: p.coords.accuracy }),
      (e) => reject(new GeoError(geoFailureOf(e.code))),
      { enableHighAccuracy: true, timeout: GEO_TIMEOUT_MS, maximumAge: 0 },
    );
  });
}
