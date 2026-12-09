import { useCopy } from "../ui/copy";
import { useEffect, useRef, useState } from "react";
import {
  RoomChatOverlay,
  RoomChatToggle,
} from "../components/living/RoomChatOverlay";
import type { RoomInteractionSession } from "../lib/room-interactions";
import type { PresenterState, StageSend } from "./PresenterStage";

const biliID = /^BV[0-9a-zA-Z]{10}$/;
export function parseWatchInput(
  input: string,
  t: ReturnType<typeof useCopy>["t"],
): string {
  const text = input.trim();
  const url = new URL(
    biliID.test(text) ? "https://www.bilibili.com/video/" + text : text,
  );
  if (url.protocol !== "https:" || url.username || url.password)
    throw Error(t("stage.invalidVideo"));
  if (
    ["bilibili.com", "www.bilibili.com", "m.bilibili.com"].includes(
      url.hostname,
    )
  ) {
    const id = /^\/video\/(BV[a-zA-Z0-9]{10})\/?$/.exec(url.pathname)?.[1];
    const p = Number(url.searchParams.get("p") ?? "1");
    if (!id || !Number.isInteger(p) || p < 1 || p > 10000)
      throw Error(t("stage.invalidBV"));
    return "https://www.bilibili.com/video/" + id + "?p=" + p;
  }
  if (url.hostname === "b23.tv") throw Error(t("stage.shortLink"));
  return url.href;
}

type Watch = NonNullable<PresenterState["watch"]>;
function Movie({
  watch,
  owner,
  send,
  chat,
}: {
  watch: Watch;
  owner: boolean;
  send: StageSend;
  chat: RoomInteractionSession | null;
}) {
  const { t } = useCopy();
  const video = useRef<HTMLVideoElement>(null);
  const [direct, setDirect] = useState<string>();
  const [embed, setEmbed] = useState(false);
  const [error, setError] = useState("");
  const [blocked, setBlocked] = useState(false);
  const [seek, setSeek] = useState("");
  const [elapsed, setElapsed] = useState(watch.position);
  const [duration, setDuration] = useState(0);
  const url = new URL(watch.url);
  const id =
    url.hostname === "www.bilibili.com" ? url.pathname.split("/")[2] : "";
  const part = url.searchParams.get("p") ?? "1";
  const anchor = useRef({ watch, at: performance.now() });
  useEffect(() => {
    anchor.current = { watch, at: performance.now() };
  }, [watch]);
  const target = () => {
    const { watch: w, at } = anchor.current;
    return w.position + (w.playing ? (performance.now() - at) / 1000 : 0);
  };
  useEffect(() => {
    if (!id) {
      setDirect(watch.url);
      return;
    }
    const controller = new AbortController();
    const query = new URLSearchParams({ bvid: id, p: part });
    void fetch("/api/stage/bilibili?" + query, {
      method: "POST",
      signal: controller.signal,
    })
      .then(async (response) => {
        if (!response.ok) throw Error();
        const result = (await response.json()) as { url: string };
        if (!controller.signal.aborted) setDirect(result.url);
      })
      .catch(() => {
        if (!controller.signal.aborted) setEmbed(true);
      });
    return () => controller.abort();
  }, [id, part, watch.url]);
  useEffect(() => {
    const el = video.current;
    const sync = () => {
      const time = target();
      setElapsed(time);
      if (!el || el.readyState < 1) return;
      const end = Number.isFinite(el.duration) ? el.duration : Infinity;
      if (Math.abs(el.currentTime - Math.min(time, end)) > 0.75)
        el.currentTime = Math.min(time, end);
      if (!watch.playing) el.pause();
      else if (el.paused && time < end && !blocked)
        void el.play().catch(() => setBlocked(true));
    };
    sync();
    el?.addEventListener("loadedmetadata", sync);
    const timer = window.setInterval(sync, 1000);
    return () => {
      clearInterval(timer);
      el?.removeEventListener("loadedmetadata", sync);
    };
  }, [watch, direct, embed, blocked]);
  function control(action: "play" | "pause" | "seek", position: number) {
    if (Number.isFinite(position))
      send({
        type: "stage-action",
        action,
        position: Math.max(0, Math.min(604800, position)),
        generation: watch.generation,
      });
  }
  // The official player exposes start time and autoplay as URL parameters.
  // Destroy it on pause to stop sound; seek/play remount at the room's timestamp.
  const [embedStart, setEmbedStart] = useState({ position: 0, key: 0 });
  useEffect(() => {
    if (embed)
      setEmbedStart((previous) => ({
        position: Math.floor(target()),
        key: previous.key + 1,
      }));
  }, [watch, embed]);
  const alignPlayer = () => setEmbedStart(previous => ({
    position: Math.floor(target()), key: previous.key + 1,
  }));
  const iframeQuery = new URLSearchParams({
    bvid: id ?? "",
    p: part,
    t: String(embedStart.position),
    autoplay: "1",
    danmaku: "1",
  });
  return (
    <>
      <div className="stage-cinema">
        {embed ? (
          watch.playing ? (
            <iframe
              key={embedStart.key}
              title={t("stage.biliPlayer")}
              src={"https://player.bilibili.com/player.html?" + iframeQuery}
              allow="autoplay; fullscreen"
              allowFullScreen
            />
          ) : (
            <p>
              {t("stage.paused")} · {Math.floor(watch.position)}{" "}
              {t("stage.seconds")}
            </p>
          )
        ) : direct ? (
          <video
            ref={video}
            src={direct}
            playsInline
            preload="metadata"
            onDurationChange={(e) =>
              setDuration(
                Number.isFinite(e.currentTarget.duration)
                  ? e.currentTarget.duration
                  : 0,
              )
            }
            onEnded={(e) => {
              if (owner && watch.playing)
                control("pause", e.currentTarget.currentTime);
            }}
            onError={() =>
              id ? setEmbed(true) : setError(t("stage.cannotPlay"))
            }
          />
        ) : (
          <p>{t("stage.resolving")}</p>
        )}
        <RoomChatOverlay session={chat} visible />
      </div>
      <div className="stage-strip">
        {owner && (
          <button
            className="lr-btn is-compact"
            onClick={() => control(watch.playing ? "pause" : "play", target())}
          >
            {watch.playing ? t("stage.pause") : t("stage.play")}
          </button>
        )}
        <output>
          {Math.floor(elapsed)} {t("stage.seconds")}
          {duration > 0 &&
            " / " + Math.floor(duration) + " " + t("stage.seconds")}
        </output>
        {owner && (
          <form
            onSubmit={(e) => {
              e.preventDefault();
              if (seek !== "") control("seek", Number(seek));
            }}
          >
            <input
              type="number"
              aria-label={t("stage.seekSeconds")}
              placeholder={t("stage.seconds")}
              required
              min="0"
              max={duration || 604800}
              value={seek}
              onChange={(e) => setSeek(e.target.value)}
            />
            <button className="lr-btn is-compact">{t("stage.seek")}</button>
          </form>
        )}
        {embed && watch.playing && <button className="lr-btn is-compact" onClick={alignPlayer}>{t("stage.align")}</button>}
        {blocked && watch.playing && !embed && (
          <button
            className="lr-btn"
            onClick={() => {
              void video.current
                ?.play()
                .then(() => setBlocked(false))
                .catch(() => setError(t("stage.blocked")));
            }}
          >
            {t("stage.localPlay")}
          </button>
        )}
        <RoomChatToggle session={chat} />
      </div>
      {embed && <p role="status">{t("stage.embedNote")}</p>}
      {error && <p role="alert">{error}</p>}
    </>
  );
}

export function WatchStage({
  watch,
  owner,
  send,
  chat,
}: {
  watch?: Watch;
  owner: boolean;
  send: StageSend;
  chat: RoomInteractionSession | null;
}) {
  const { t } = useCopy();
  const [input, setInput] = useState("");
  const [error, setError] = useState("");
  return (
    <section className="presenter-stage" aria-label={t("stage.watch")}>
      {owner && (
        <form
          className="stage-strip"
          onSubmit={(event) => {
            event.preventDefault();
            try {
              const value = parseWatchInput(input, t);
              if (value.length > 8192) throw Error(t("stage.tooLong"));
              send({ type: "stage-action", action: "source", value });
              setError("");
            } catch (e) {
              setError(
                e instanceof TypeError
                  ? t("stage.invalidVideo")
                  : String((e as Error).message),
              );
            }
          }}
        >
          <input
            type="text"
            aria-label={t("stage.address")}
            placeholder={t("stage.placeholder")}
            value={input}
            onChange={(e) => setInput(e.target.value)}
            required
            maxLength={8192}
          />
          <button className="lr-btn is-compact">{t("stage.load")}</button>
        </form>
      )}
      {error && <p role="alert">{error}</p>}
      {watch ? (
        <Movie
          key={watch.generation}
          watch={watch}
          owner={owner}
          send={send}
          chat={chat}
        />
      ) : (
        <div className="sky-empty-screen"><span aria-hidden="true">✧</span><p>{t("stage.waiting")}</p></div>
      )}
    </section>
  );
}
