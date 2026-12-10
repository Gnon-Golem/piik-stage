import { useCallback, useEffect, useRef, useState } from "react";
import { useCopy } from "../ui/copy";
import {
  biliAPI,
  clock,
  watchInput,
  type Account,
  type Catalog,
} from "./watch-library";
import { WatchLogin } from "./WatchLogin";
import type { PresenterState, StageSend } from "./PresenterStage";

export function WatchLibrary({
  account,
  setAccount,
  owner,
  roomSize,
  send,
  close,
  folder,
}: {
  folder?: NonNullable<PresenterState["queue"]>[number];
  account: Account | null;
  setAccount: (v: Account | null) => void;
  owner: boolean;
  roomSize: number;
  send: StageSend;
  close: () => void;
}) {
  const { t } = useCopy();
  const setter = useRef(setAccount);
  setter.current = setAccount;
  const connected = useCallback((v: Account) => setter.current(v), []);
  const dialog = useRef<HTMLDialogElement>(null);
  const [input, setInput] = useState("");
  const [secret, setSecret] = useState("");
  const [share, setShare] = useState(false);
  const [catalog, setCatalog] = useState<Catalog>();
  const [selected, setSelected] = useState<Set<string>>(new Set());
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState("");
  const request = useRef<AbortController | null>(null);
  useEffect(() => {
    const el = dialog.current!;
    el.showModal();
    return () => {
      el.close();
      request.current?.abort();
    };
  }, []);
  async function run(
    task: (signal: AbortSignal) => Promise<void>,
    failure: string,
  ) {
    const controller = new AbortController();
    request.current?.abort();
    request.current = controller;
    setBusy(true);
    setError("");
    try {
      await task(controller.signal);
    } catch {
      if (!controller.signal.aborted) setError(failure);
    } finally {
      if (!controller.signal.aborted) setBusy(false);
    }
  }
  function parse(raw = input) {
    setCatalog(undefined);
    setSelected(new Set());
    void run(async (signal) => {
      const { id, page, direct } = watchInput(raw);
      const result = id
        ? await biliAPI<Catalog>(
            "/catalog",
            { id, credential: account?.credential },
            signal,
          )
        : {
            title: new URL(direct!).hostname,
            cover: "",
            episodes: [
              {
                url: direct!,
                title: decodeURIComponent(
                  new URL(direct!).pathname.split("/").pop() || direct!,
                ),
                duration: 0,
              },
            ],
          };
      if (signal.aborted) return;
      const start = id?.startsWith("ep")
        ? result.episodes.find((e) => e.url.endsWith("/" + id))
        : result.episodes[page - 1];
      if (!start) throw Error();
      setCatalog(result);
      setSelected(new Set([start.url]));
    }, t("watch.parseError"));
  }
  useEffect(() => {
    if (folder) parse(folder.url);
  }, [folder?.id]);
  const showLibrary = owner || !!folder;
  const canShare =
    !!account &&
    !!catalog?.episodes[0]?.url.startsWith("https://www.bilibili.com/");
  function canSaveSeries() {
    return catalog && catalog.episodes.length > 1 && !!watchInput(input).id;
  }
  return (
    <dialog
      className="watch-dialog"
      ref={dialog}
      onCancel={close}
      aria-labelledby="watch-library-title"
    >
      <header>
        <h2 id="watch-library-title">{folder?.title || t("watch.add")}</h2>
        <button
          className="lr-btn is-compact"
          aria-label={t("watch.close")}
          onClick={close}
        >
          ×
        </button>
      </header>
      <div
        className={showLibrary ? "watch-library" : "watch-library account-only"}
      >
        <div className="watch-tools">
          <h3>Bilibili</h3>
          {showLibrary && !folder && (
            <form
              onSubmit={(e) => {
                e.preventDefault();
                parse();
              }}
            >
              <label>
                {t("stage.address")}
                <input
                  required
                  autoFocus
                  value={input}
                  maxLength={8192}
                  placeholder="BV / ss / ep · bilibili.com"
                  disabled={busy}
                  onChange={(e) => {
                    setInput(e.target.value);
                    setCatalog(undefined);
                    setError("");
                  }}
                />
              </label>
              <button className="lr-btn" disabled={busy}>
                {t("watch.resolve")}
              </button>
            </form>
          )}
          {owner && !folder && (
            <details>
              <summary>{t("watch.account")}</summary>
              {account ? (
                <button
                  className="lr-btn"
                  disabled={busy}
                  onClick={() => {
                    setAccount(null);
                    setShare(false);
                  }}
                >
                  {t("watch.disconnect")}
                </button>
              ) : (
                <form
                  onSubmit={(e) => {
                    e.preventDefault();
                    void run(async (signal) => {
                      const credential = secret.trim();
                      await biliAPI<{ connected: true }>(
                        "/account",
                        { credential },
                        signal,
                      );
                      if (!signal.aborted) {
                        setAccount({ credential });
                        setSecret("");
                      }
                    }, t("watch.accountError"));
                  }}
                >
                  <WatchLogin connected={connected} />
                  <label>
                    SESSDATA
                    <input
                      type="password"
                      autoComplete="off"
                      required
                      maxLength={512}
                      value={secret}
                      onChange={(e) => setSecret(e.target.value)}
                    />
                  </label>
                  <small>{t("watch.accountHint")}</small>
                  <button className="lr-btn" disabled={busy}>
                    {t("watch.connect")}
                  </button>
                </form>
              )}
            </details>
          )}
          {showLibrary && !folder && owner && account && (
            <label className="watch-check">
              <input
                type="checkbox"
                checked={share}
                onChange={(e) => setShare(e.target.checked)}
              />
              {t("watch.share")}
            </label>
          )}
          {busy && <p role="status">{t("stage.resolving")}</p>}
          {error && <p role="alert">{error}</p>}
        </div>
        {showLibrary && (
          <section className="watch-results">
            {catalog ? (
              <>
                <div className="watch-poster">
                  {catalog.cover && (
                    <img
                      src={catalog.cover}
                      referrerPolicy="no-referrer"
                      alt=""
                    />
                  )}
                  <div>
                    <h3>{catalog.title}</h3>
                    <small>
                      {catalog.episodes.length} · {t("watch.parts")}
                    </small>
                  </div>
                </div>
                <div className="watch-select">
                  <strong>{t("watch.pick")}</strong>
                  <button
                    className="lr-btn is-compact"
                    onClick={() =>
                      setSelected(
                        selected.size === catalog.episodes.length
                          ? new Set()
                          : new Set(catalog.episodes.map((e) => e.url)),
                      )
                    }
                  >
                    {t(
                      selected.size === catalog.episodes.length
                        ? "watch.unselect"
                        : "watch.all",
                    )}
                  </button>
                </div>
                <div className="watch-episodes">
                  {catalog.episodes.map((ep) => (
                    <label key={ep.url}>
                      <input
                        type="checkbox"
                        checked={selected.has(ep.url)}
                        onChange={() => {
                          const next = new Set(selected);
                          if (!next.delete(ep.url)) next.add(ep.url);
                          setSelected(next);
                        }}
                      />
                      <span>{ep.title}</span>
                      <small>{ep.duration > 0 && clock(ep.duration)}</small>
                    </label>
                  ))}
                </div>
                {owner && !folder && canSaveSeries() && (
                  <button
                    className="lr-btn"
                    disabled={roomSize >= 100}
                    onClick={() => {
                      const id = watchInput(input).id!;
                      const url = id.startsWith("BV")
                        ? "https://www.bilibili.com/video/" + id
                        : "https://www.bilibili.com/bangumi/play/" + id;
                      send({
                        type: "stage-action",
                        action: "enqueue",
                        items: [{ url, title: catalog.title, folder: true }],
                        credential:
                          share && account ? account.credential : undefined,
                      });
                      close();
                    }}
                  >
                    {t("watch.saveSeries")}
                  </button>
                )}
                {owner && (
                  <button
                    className="lr-btn watch-primary"
                    disabled={
                      busy || !selected.size || selected.size + roomSize > 100
                    }
                    onClick={() => {
                      const items = catalog.episodes
                        .filter((e) => selected.has(e.url))
                        .map(({ url, title }) => ({ url, title }));
                      send({
                        type: "stage-action",
                        action: "enqueue",
                        items,
                        value: folder?.id,
                        credential:
                          share && canShare ? account!.credential : undefined,
                      });
                      close();
                    }}
                  >
                    {t("watch.enqueue")} · {selected.size}
                  </button>
                )}
                {selected.size + roomSize > 100 && (
                  <small>{t("watch.limit")}</small>
                )}
              </>
            ) : (
              <div className="watch-placeholder">
                <span aria-hidden="true">✧</span>
                <p>{t("watch.preview")}</p>
              </div>
            )}
          </section>
        )}
      </div>
    </dialog>
  );
}
