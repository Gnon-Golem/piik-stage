import { useEffect, useRef, useState, type RefObject } from "react";
import { biliAPI } from "./watch-library";
import { useCopy } from "../ui/copy";

type Comment = { time: number; mode: number; color: number; text: string };
type Flight = Comment & { lane: number; width: number; end: number };
export function WatchDanmaku({
  video,
  ticket,
  generation,
  opacity,
  scale,
}: {
  video: RefObject<HTMLVideoElement | null>;
  ticket?: string;
  generation: string;
  opacity: number;
  scale: number;
}) {
  const { t } = useCopy();
  const canvas = useRef<HTMLCanvasElement>(null);
  const [comments, setComments] = useState<Comment[]>([]),
    [failed, setFailed] = useState(false);
  useEffect(() => {
    const abort = new AbortController();
    setFailed(false);
    void biliAPI<Comment[]>("/comments", { ticket, generation }, abort.signal)
      .then((v) => {
        if (!abort.signal.aborted) setComments(v);
      })
      .catch(() => {
        if (!abort.signal.aborted) setFailed(true);
      });
    return () => abort.abort();
  }, [ticket, generation]);
  useEffect(() => {
    const surface = canvas.current,
      el = video.current;
    if (!surface || !el) return;
    const ctx = surface.getContext("2d");
    if (!ctx) return;
    let flights: Flight[] = [],
      w = 0,
      h = 0,
      font = 18,
      speed = 80,
      maxLife = 0,
      frame = 0;
    function layout() {
      w = surface!.clientWidth;
      h = surface!.clientHeight;
      if (!w || !h) return;
      const dpr = Math.min(window.devicePixelRatio || 1, 2);
      surface!.width = Math.round(w * dpr);
      surface!.height = Math.round(h * dpr);
      ctx!.setTransform(dpr, 0, 0, dpr, 0, 0);
      font = Math.round(Math.max(13, Math.min(26, w / 40)) * scale);
      ctx!.font =
        "600 " +
        font +
        'px system-ui,"PingFang SC","Microsoft YaHei",sans-serif';
      ctx!.lineWidth = 2.5;
      ctx!.lineJoin = "round";
      ctx!.strokeStyle = "rgba(0,0,0,.85)";
      speed = Math.max(42, w / 6);
      const count = Math.max(1, Math.floor((h * 0.75) / (font * 1.35)));
      const free = Array<number>(count).fill(-Infinity);
      flights = [];
      maxLife = 0;
      for (const c of comments) {
        const fixed = c.mode === 4 || c.mode === 5,
          width = ctx!.measureText(c.text).width;
        const reverse = c.mode === 4;
        let lane = -1;
        for (let i = 0; i < count; i++) {
          const n = reverse ? count - 1 - i : i;
          if (free[n] <= c.time) {
            lane = n;
            break;
          }
        }
        if (lane < 0) continue;
        const life = fixed ? 4 : (w + width) / speed;
        free[lane] =
          c.time + (fixed || c.mode === 6 ? life : (width + font) / speed);
        flights.push({ ...c, width, lane, end: c.time + life });
        maxLife = Math.max(maxLife, life);
      }
      draw();
    }
    function draw() {
      if (!ctx || !el) return;
      ctx.clearRect(0, 0, w, h);
      const now = el.currentTime;
      let lo = 0,
        hi = flights.length;
      while (lo < hi) {
        const mid = (lo + hi) >>> 1;
        if (flights[mid].time < now - maxLife) lo = mid + 1;
        else hi = mid;
      }
      for (let i = lo; i < flights.length && flights[i].time <= now; i++) {
        const c = flights[i];
        if (c.end <= now) continue;
        const traveled = (now - c.time) * speed;
        const x =
          c.mode === 4 || c.mode === 5
            ? (w - c.width) / 2
            : c.mode === 6
              ? -c.width + traveled
              : w - traveled;
        const y = font + 4 + c.lane * font * 1.35;
        ctx.fillStyle = "#" + c.color.toString(16).padStart(6, "0");
        ctx.strokeText(c.text, x, y);
        ctx.fillText(c.text, x, y);
      }
    }
    function tick() {
      draw();
      if (!el!.paused && !el!.ended) frame = requestAnimationFrame(tick);
    }
    function start() {
      cancelAnimationFrame(frame);
      tick();
    }
    const size = new ResizeObserver(layout);
    size.observe(surface);
    layout();
    start();
    el.addEventListener("play", start);
    el.addEventListener("seeked", draw);
    el.addEventListener("pause", draw);
    return () => {
      size.disconnect();
      cancelAnimationFrame(frame);
      el.removeEventListener("play", start);
      el.removeEventListener("seeked", draw);
      el.removeEventListener("pause", draw);
    };
  }, [comments, video, scale]);
  return (
    <>
      <canvas
        className="watch-danmaku"
        ref={canvas}
        style={{ opacity }}
        aria-label={t("watch.dm")}
      />
      {failed && (
        <small className="watch-dm-error" role="status">
          {t("watch.dmError")}
        </small>
      )}
    </>
  );
}
