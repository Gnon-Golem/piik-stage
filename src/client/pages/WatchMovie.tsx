import { useEffect, useRef, useState, useSyncExternalStore } from "react";
import { WatchDanmaku } from "./WatchDanmaku";
import { Glyph } from "../ui/icons";
import type { MediaPlayerClass } from "dashjs";
import { useCopy } from "../ui/copy";
import type { PresenterState, StageSend } from "./PresenterStage";
import type { RoomInteractionSession } from "../lib/room-interactions";
import {
  RoomChatOverlay,
  RoomChatToggle,
} from "../components/living/RoomChatOverlay";
import { biliAPI, clock } from "./watch-library";

function CommentComposer({ session }: { session: RoomInteractionSession }) {
  const { t } = useCopy(),
    [draft, setDraft] = useState("");
  const status = useSyncExternalStore(session.subscribe, session.getSnapshot);
  return (
    <form
      className="watch-compose watch-player-compose"
      onSubmit={(e) => {
        e.preventDefault();
        if (session.send({ kind: "chat", text: draft.trim() })) {
          setDraft("");
          session.setOverlayEnabled(true);
        }
      }}
    >
      <input
        autoFocus
        maxLength={280}
        value={draft}
        aria-label={t("watch.sendDm")}
        placeholder={t("watch.sendDm")}
        onChange={(e) => setDraft(e.target.value)}
      />
      <button
        className="lr-btn is-compact"
        disabled={
          !status.ready ||
          !!status.pending ||
          status.coolingDown ||
          !draft.trim()
        }
      >
        {t("watch.send")}
      </button>
    </form>
  );
}
type Watch = NonNullable<PresenterState["watch"]>;
export function WatchMovie({
  watch,
  owner,
  send,
  chat,
  credential,
  previous,
  next,
  select,
  shared,
}: {
  watch: Watch;
  owner: boolean;
  send: StageSend;
  chat: RoomInteractionSession | null;
  credential?: string;
  shared: boolean;
  previous?: string;
  next?: string;
  select: (id: string) => void;
}) {
  const { t } = useCopy();
  const video = useRef<HTMLVideoElement>(null),
    screen = useRef<HTMLDivElement>(null);
  const dashPlayer = useRef<MediaPlayerClass | undefined>(undefined);
  const [qualities, setQualities] = useState<{ id: string; height: number }[]>(
      [],
    ),
    [quality, setQuality] = useState("");
  const [settings, setSettings] = useState(false),
    [volume, setVolume] = useState(1),
    [dm, setDM] = useState(true);
  const [opacity, setOpacity] = useState(0.9),
    [scale, setScale] = useState(1),
    [offset, setOffset] = useState(0);
  const [pipError, setPipError] = useState(false),
    [compose, setCompose] = useState(false);
  function chooseQuality(id: string) {
    const player = dashPlayer.current;
    if (!player) return;
    player.updateSettings({
      streaming: { abr: { autoSwitchBitrate: { video: !id } } },
    });
    if (id) player.setRepresentationForTypeById("video", id, true);
    setQuality(id);
  }
  useEffect(() => {
    if (video.current) video.current.volume = volume;
  }, [volume]);
  const isBili = new URL(watch.url).hostname === "www.bilibili.com";

  const [blocked, setBlocked] = useState(false),
    [error, setError] = useState(false),
    [retry, setRetry] = useState(0);
  const [muted, setMuted] = useState(false),
    [duration, setDuration] = useState(0),
    [elapsed, setElapsed] = useState(0);
  const [embed, setEmbed] = useState(false),
    [align, setAlign] = useState(0);
  const anchor = useRef({ watch, at: performance.now() });
  useEffect(() => {
    anchor.current = { watch, at: performance.now() };
  }, [watch]);
  function target() {
    const { watch: w, at } = anchor.current;
    return (
      w.position +
      (w.playing ? ((performance.now() - at) / 1000) * (w.rate ?? 1) : 0)
    );
  }
  useEffect(() => {
    const el = video.current!,
      abort = new AbortController();
    let player: MediaPlayerClass | undefined,
      blob = "";
    let fallback = false;
    const url = new URL(watch.url);
    setError(false);
    setEmbed(false);
    setBlocked(false);
    function fail() {
      if (abort.signal.aborted) return;
      if (
        url.pathname.startsWith("/video/BV") &&
        url.hostname === "www.bilibili.com" &&
        !credential &&
        !shared
      ) {
        setEmbed(true);
      } else setError(true);
    }
    async function load(dash: boolean) {
      if (abort.signal.aborted) return;
      try {
        if (url.hostname !== "www.bilibili.com") {
          el.src = url.href;
          return;
        }
        const media = await biliAPI<{ url?: string; manifest?: string }>(
          "",
          {
            ticket: watch.mediaTicket,
            generation: watch.generation,
            credential,
            dash,
          },
          abort.signal,
        );
        if (abort.signal.aborted) return;
        if (media.url) {
          setQualities([]);
          setQuality("");
          dashPlayer.current = undefined;
          el.src = media.url;
          return;
        }
        if (!media.manifest || !dash) throw Error();
        const { MediaPlayer } = await import("dashjs");
        if (abort.signal.aborted) return;
        const doc = new DOMParser().parseFromString(
          media.manifest,
          "application/xml",
        );
        for (const base of doc.querySelectorAll("BaseURL"))
          base.textContent = new URL(base.textContent!, location.origin).href;
        blob = URL.createObjectURL(
          new Blob([new XMLSerializer().serializeToString(doc)], {
            type: "application/dash+xml",
          }),
        );
        player = MediaPlayer().create();
        dashPlayer.current = player;
        player.on(MediaPlayer.events.STREAM_INITIALIZED, () => {
          if (!abort.signal.aborted && player)
            setQualities(
              player
                .getRepresentationsByType("video")
                .map((r) => ({ id: r.id, height: r.height })),
            );
        });
        player.on(MediaPlayer.events.ERROR, () => {
          if (!abort.signal.aborted && !fallback) {
            fallback = true;
            player?.reset();
            void load(false);
          }
        });
        player.initialize(el, blob, false);
      } catch {
        if (!abort.signal.aborted) {
          if (dash) void load(false);
          else fail();
        }
      }
    }
    void load(typeof MediaSource !== "undefined");
    el.addEventListener("error", fail);
    return () => {
      dashPlayer.current = undefined;
      abort.abort();
      el.removeEventListener("error", fail);
      player?.reset();
      if (blob) URL.revokeObjectURL(blob);
      el.removeAttribute("src");
      el.load();
    };
  }, [
    watch.url,
    watch.generation,
    watch.mediaTicket,
    credential,
    retry,
    shared,
  ]);
  useEffect(() => {
    const el = video.current;
    function sync() {
      const time = target();
      setElapsed(time);
      if (!el || el.readyState < 1 || embed || error) return;
      setOffset(el.currentTime - time);
      el.playbackRate = watch.rate ?? 1;
      if (Math.abs(time - el.currentTime) > 0.75)
        el.currentTime = Math.min(
          time,
          Number.isFinite(el.duration) ? el.duration : time,
        );
      if (!watch.playing) el.pause();
      else if (el.paused && !blocked && !el.ended)
        void el.play().catch((e: Error) => {
          if (e.name === "NotAllowedError") setBlocked(true);
        });
    }
    sync();
    el?.addEventListener("loadedmetadata", sync);
    const timer = setInterval(sync, 500);
    return () => {
      clearInterval(timer);
      el?.removeEventListener("loadedmetadata", sync);
    };
  }, [watch, blocked, embed, error]);
  function control(action: "seek" | "play" | "pause", position: number) {
    send({
      type: "stage-action",
      action,
      generation: watch.generation,
      position: Math.min(604800, Math.max(0, position)),
    });
  }
  const url = new URL(watch.url);
  const embedded = new URLSearchParams({
    bvid: url.pathname.split("/")[2] ?? "",
    p: url.searchParams.get("p") ?? "1",
    t: String(Math.floor(align || watch.position)),
    autoplay: "1",
    danmaku: dm ? "1" : "0",
  });
  return (
    <div className="watch-projection" ref={screen}>
      <div className="stage-cinema">
        <video
          ref={video}
          style={{ display: embed || error ? "none" : undefined }}
          playsInline
          preload="metadata"
          muted={muted}
          onDurationChange={(e) =>
            setDuration(
              Number.isFinite(e.currentTarget.duration)
                ? e.currentTarget.duration
                : 0,
            )
          }
          onEnded={(e) => {
            if (owner && watch.playing) {
              if (next) select(next);
              else control("pause", e.currentTarget.currentTime);
            }
          }}
        />
        {embed &&
          (watch.playing ? (
            <iframe
              title={t("stage.biliPlayer")}
              src={"https://player.bilibili.com/player.html?" + embedded}
              allow="autoplay; fullscreen"
              allowFullScreen
            />
          ) : (
            <p>{t("stage.paused")}</p>
          ))}
        {error && (
          <div role="alert">
            <p>{t(owner ? "watch.playError" : "watch.guestError")}</p>
            <button className="lr-btn" onClick={() => setRetry((v) => v + 1)}>
              {t("watch.retry")}
            </button>
          </div>
        )}
        {blocked && watch.playing && !embed && (
          <button
            className="lr-btn watch-unblock"
            onClick={() =>
              void video.current
                ?.play()
                .then(() => setBlocked(false))
                .catch(() => setError(true))
            }
          >
            {t("stage.localPlay")}
          </button>
        )}
        {dm && isBili && !embed && !error && (
          <WatchDanmaku
            video={video}
            ticket={watch.mediaTicket}
            generation={watch.generation}
            opacity={opacity}
            scale={scale}
          />
        )}
        <RoomChatOverlay session={chat} visible />
      </div>
      <div className="watch-transport">
        <input
          className="watch-timeline"
          aria-label={t("stage.seek")}
          type="range"
          min="0"
          max={duration || 0}
          step=".25"
          value={Math.min(elapsed, duration)}
          disabled={!owner || !duration}
          onChange={(e) => control("seek", Number(e.target.value))}
        />
        <div className="watch-control-row">
          {owner && (
            <>
              <button
                title={t("watch.prev")}
                aria-label={t("watch.prev")}
                disabled={!previous}
                onClick={() => select(previous!)}
              >
                <Glyph name="arrowLeft" size={17} />
              </button>
              <button
                title={t(watch.playing ? "stage.pause" : "stage.play")}
                aria-label={t(watch.playing ? "stage.pause" : "stage.play")}
                onClick={() =>
                  control(
                    watch.playing ? "pause" : "play",
                    duration && target() >= duration ? 0 : target(),
                  )
                }
              >
                <Glyph name={watch.playing ? "pause" : "play"} size={19} />
              </button>
              <button
                title={t("watch.next")}
                aria-label={t("watch.next")}
                disabled={!next}
                onClick={() => select(next!)}
              >
                <Glyph name="arrowRight" size={17} />
              </button>
            </>
          )}
          <output>
            {clock(Math.min(elapsed, duration || elapsed))}
            {duration > 0 && " / " + clock(duration)}
          </output>
          <span className="watch-spacer" />
          {!embed && (
            <button
              aria-pressed={muted}
              title={t(muted ? "watch.unmute" : "watch.mute")}
              aria-label={t(muted ? "watch.unmute" : "watch.mute")}
              onClick={() => setMuted(!muted)}
            >
              <Glyph name={muted ? "speakerOff" : "speaker"} size={18} />
            </button>
          )}
          {isBili && (
            <button
              className="watch-dm-toggle"
              aria-pressed={dm}
              title={t("watch.dm")}
              onClick={() => setDM(!dm)}
            >
              <Glyph name="danmaku" size={17} />
              {t("watch.dmShort")}
            </button>
          )}
          {chat && (
            <button
              aria-label={t("watch.sendDm")}
              title={t("watch.sendDm")}
              aria-expanded={compose}
              onClick={() => setCompose(!compose)}
            >
              <Glyph name="chat" size={18} />
            </button>
          )}
          <button
            aria-expanded={settings}
            title={t("watch.options")}
            aria-label={t("watch.options")}
            onClick={() => setSettings(!settings)}
          >
            <Glyph name="sliders" size={18} />
          </button>
          {!embed && document.pictureInPictureEnabled && (
            <button
              title={t("watch.pip")}
              aria-label={t("watch.pip")}
              onClick={() => {
                setPipError(false);
                const op = document.pictureInPictureElement
                  ? document.exitPictureInPicture()
                  : video.current?.requestPictureInPicture();
                void op?.catch(() => setPipError(true));
              }}
            >
              <Glyph name="pip" size={18} />
            </button>
          )}
          <button
            title={t("watch.fullscreen")}
            aria-label={t("watch.fullscreen")}
            onClick={() => {
              if (document.fullscreenElement) void document.exitFullscreen();
              else void screen.current?.requestFullscreen?.();
            }}
          >
            <Glyph name="expand" size={18} />
          </button>
        </div>
        {compose && chat && <CommentComposer session={chat} />}
        {settings && (
          <div className="watch-options">
            {!embed && (
              <label>
                {t("watch.volume")}
                <input
                  aria-label={t("watch.volume")}
                  type="range"
                  min="0"
                  max="1"
                  step=".05"
                  value={muted ? 0 : volume}
                  onChange={(e) => {
                    setVolume(Number(e.target.value));
                    setMuted(false);
                  }}
                />
              </label>
            )}
            {!embed && (
              <label>
                {t("watch.rate")}
                <select
                  disabled={!owner}
                  value={watch.rate ?? 1}
                  onChange={(e) =>
                    send({
                      type: "stage-action",
                      action: "rate",
                      generation: watch.generation,
                      position: Math.min(604800, target()),
                      rate: Number(e.target.value),
                    })
                  }
                >
                  {[0.5, 0.75, 1, 1.25, 1.5, 2].map((r) => (
                    <option key={r} value={r}>
                      {r}×
                    </option>
                  ))}
                </select>
              </label>
            )}
            {qualities.length > 0 && (
              <label>
                {t("watch.quality")}
                <select
                  value={quality}
                  onChange={(e) => chooseQuality(e.target.value)}
                >
                  <option value="">{t("watch.auto")}</option>
                  {qualities.map((q) => (
                    <option key={q.id} value={q.id}>
                      {q.height}p
                    </option>
                  ))}
                </select>
              </label>
            )}
            {isBili && !embed && (
              <>
                <label>
                  {t("watch.dmOpacity")}
                  <input
                    aria-label={t("watch.dmOpacity")}
                    type="range"
                    min=".2"
                    max="1"
                    step=".1"
                    value={opacity}
                    onChange={(e) => setOpacity(Number(e.target.value))}
                  />
                </label>
                <label>
                  {t("watch.dmSize")}
                  <select
                    value={scale}
                    onChange={(e) => setScale(Number(e.target.value))}
                  >
                    {[0.8, 1, 1.2, 1.5].map((n) => (
                      <option key={n} value={n}>
                        {Math.round(n * 100)}%
                      </option>
                    ))}
                  </select>
                </label>
              </>
            )}
            <label>
              {t("watch.roomDm")}
              <RoomChatToggle session={chat} />
            </label>
            <button
              className="lr-btn is-compact"
              onClick={() => {
                if (embed) setAlign(Math.floor(target()));
                else if (video.current && video.current.readyState > 0)
                  video.current.currentTime = target();
              }}
            >
              {t("stage.align")}
              {!embed && " · " + offset.toFixed(2) + "s"}
            </button>
          </div>
        )}
        {pipError && <p role="status">{t("watch.pipError")}</p>}
      </div>
      {embed && <p>{t("stage.embedNote")}</p>}
    </div>
  );
}
