import { useEffect, useRef, useState } from "react";
import type { GetRawAssetResponse } from "@client/retrieval/v1/retrieval_pb";

type Props = {
  picture: GetRawAssetResponse;
  playing: boolean;
  onError: (failed: boolean) => void;
};

// A GIF in an <img> cannot pause at its current frame. Use WebCodecs when
// available. Only the visible frame is retained while the player is paused.
// Returning to the viewport rechecks the authenticated download URL.
export function MotionImage({ picture, playing, onError }: Props) {
  const { signedUrl, posterUrl, caption, mimeType } = picture;
  const host = useRef<HTMLSpanElement>(null);
  const canvas = useRef<HTMLCanvasElement>(null);
  const next = useRef(0);
  const [visible, show] = useState(typeof IntersectionObserver === "undefined");
  const [native, fallback] = useState(typeof ImageDecoder === "undefined");
  const [drawn, ready] = useState(false);
  const label = caption || "操作动图";

  useEffect(() => {
    if (!host.current || typeof IntersectionObserver === "undefined") return;
    const observer = new IntersectionObserver(([rect]) =>
      show(!!rect?.isIntersecting),
    );
    observer.observe(host.current);
    return () => observer.disconnect();
  }, []);

  useEffect(() => {
    if (native || !playing || !visible) return;
    const stop = new AbortController();
    const { signal } = stop;
    let timer: number | undefined;
    let decoder: ImageDecoder | undefined;
    async function start() {
      // The RPC supplies the same authenticated file used by the image and
      // download controls. Never forward credentials to a different origin.
      const response = await fetch(signedUrl, {
        mode: "same-origin",
        credentials: "same-origin",
        signal,
      });
      if (!response.ok) {
        if (!signal.aborted) onError(true);
        return;
      }
      const data = await response.arrayBuffer();
      const target = canvas.current;
      if (!target || signal.aborted) return;
      const context = target.getContext("2d");
      if (!context) return fallback(true);
      const track = new ImageDecoder({
        type: mimeType,
        data,
        preferAnimation: true,
      });
      decoder = track;
      await track.tracks.ready;
      const count = track.tracks.selectedTrack?.frameCount;
      if (!count) return fallback(true);
      async function frame() {
        const { image } = await track.decode({ frameIndex: next.current });
        try {
          if (signal.aborted) return;
          target!.width = image.displayWidth;
          target!.height = image.displayHeight;
          context!.drawImage(image, 0, 0);
          ready(true);
          next.current = (next.current + 1) % count!;
          const ms = (image.duration || 100_000) / 1000;
          timer = window.setTimeout(
            () => void frame().catch(unsupported),
            ms < 11 ? 100 : ms,
          );
        } finally {
          image.close();
        }
      }
      await frame();
    }
    function unsupported() {
      if (!signal.aborted) fallback(true);
    }
    void start().catch(unsupported);
    return () => {
      stop.abort();
      window.clearTimeout(timer);
      decoder?.close();
    };
  }, [native, playing, visible, signedUrl, mimeType, onError]);

  return (
    <span className="motion-image" ref={host}>
      {(!drawn || native) && (
        <img
          src={native && playing && visible ? signedUrl : posterUrl}
          alt={label}
          loading="lazy"
          onError={() => onError(true)}
        />
      )}
      {!native && (
        <canvas
          ref={canvas}
          role="img"
          aria-label={label}
          style={{ display: drawn ? "block" : "none" }}
        />
      )}
    </span>
  );
}
