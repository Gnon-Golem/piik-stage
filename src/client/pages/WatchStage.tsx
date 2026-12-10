import { useState, useSyncExternalStore } from "react";
import { useCopy } from "../ui/copy";
import type { ParticipantPresenceEntry } from "../../shared/protocol";
import { labelParticipantNames } from "../lib/viewer-presence";
import type { RoomInteractionSession } from "../lib/room-interactions";
import type { PresenterState, StageSend } from "./PresenterStage";
import { WatchLibrary } from "./WatchLibrary";
import { WatchMovie } from "./WatchMovie";
import type { Account } from "./watch-library";
import "./watch-stage.css";

function WatchChat({ chat }: { chat: RoomInteractionSession }) {
  const { t } = useCopy(),
    state = useSyncExternalStore(chat.subscribe, chat.getSnapshot),
    [draft, setDraft] = useState("");
  return (
    <>
      <div className="watch-chat-log" role="log">
        {state.messages.map(
          (m) =>
            m.payload.kind === "chat" && (
              <p key={m.id}>
                <strong>{m.sender.displayName}</strong>
                <span>{m.payload.text}</span>
              </p>
            ),
        )}
      </div>
      <form
        className="watch-compose"
        onSubmit={(e) => {
          e.preventDefault();
          if (chat.send({ kind: "chat", text: draft.trim() })) setDraft("");
        }}
      >
        <input
          aria-label={t("watch.chat")}
          placeholder={t("watch.chat")}
          value={draft}
          onChange={(e) => setDraft(e.target.value)}
        />
        <button
          className="lr-btn is-compact"
          disabled={
            !state.ready ||
            state.coolingDown ||
            !!state.pending ||
            !draft.trim()
          }
        >
          {t("watch.send")}
        </button>
      </form>
    </>
  );
}

export function WatchStage({
  state,
  members,
  owner,
  send,
  chat,
}: {
  state: PresenterState;
  members: readonly ParticipantPresenceEntry[];
  owner: boolean;
  send: StageSend;
  chat: RoomInteractionSession | null;
}) {
  const { t } = useCopy();
  const [folder, setFolder] =
    useState<NonNullable<PresenterState["queue"]>[number]>();
  function library(entry?: NonNullable<PresenterState["queue"]>[number]) {
    setFolder(entry);
    setOpen(true);
  }
  const [open, setOpen] = useState(false),
    [account, setAccount] = useState<Account | null>(null);
  const [tab, setTab] = useState<"queue" | "chat" | "members">("queue"),
    [filter, setFilter] = useState(""),
    [confirm, setConfirm] = useState(false);
  const queue = state.queue ?? [],
    watch = state.watch,
    films = queue.filter((e) => !e.folder),
    index = films.findIndex((e) => e.id === watch?.item),
    current = films[index];
  const select = (id: string) =>
    send({ type: "stage-action", action: "select", value: id });
  return (
    <section
      className="presenter-stage watch-room"
      aria-label={t("stage.watch")}
    >
      <div className="watch-screen-column">
        {watch ? (
          <WatchMovie
            key={watch.generation}
            watch={watch}
            owner={owner}
            send={send}
            chat={chat}
            credential={account?.credential}
            shared={!!current?.shared}
            previous={films[index - 1]?.id}
            next={films[index + 1]?.id}
            select={select}
          />
        ) : (
          <div className="sky-empty-screen watch-empty">
            <span aria-hidden="true">✧</span>
            <h3>{t("watch.idle")}</h3>
            <p>{t(owner ? "watch.start" : "stage.waiting")}</p>
            {owner && (
              <button className="lr-btn" onClick={() => library()}>
                {t("watch.add")}
              </button>
            )}
          </div>
        )}
        {current && (
          <div className="watch-caption">
            <small>{t("watch.now")}</small>
            <h3>{current.title}</h3>
          </div>
        )}
      </div>
      <aside className="watch-sidebar">
        <header>
          <h3>{t("watch.room")}</h3>
        </header>
        <nav aria-label={t("watch.room")}>
          {(["queue", "chat", "members"] as const).map((key) => (
            <button
              key={key}
              aria-pressed={key === tab}
              onClick={() => setTab(key)}
            >
              {t(`watch.${key}`)}
              {key === "queue" && " · " + queue.length}
              {key === "members" && " · " + members.length}
            </button>
          ))}
        </nav>
        {tab === "queue" ? (
          <div className="watch-queue">
            <div className="watch-actions">
              <input
                type="search"
                value={filter}
                aria-label={t("watch.search")}
                placeholder={t("watch.search")}
                onChange={(e) => setFilter(e.target.value)}
              />
              {owner && (
                <button className="lr-btn is-compact" onClick={() => library()}>
                  {t("watch.add")}
                </button>
              )}
            </div>
            <ol>
              {queue
                .filter((e) =>
                  e.title
                    .toLocaleLowerCase()
                    .includes(filter.trim().toLocaleLowerCase()),
                )
                .map((e) => (
                  <li
                    key={e.id}
                    className={e.id === watch?.item ? "is-current" : ""}
                  >
                    <button
                      disabled={!owner && !e.folder}
                      onClick={() => (e.folder ? library(e) : select(e.id))}
                    >
                      <strong>{e.title}</strong>
                      <small>
                        {e.folder
                          ? t("watch.dynamic")
                          : e.url.includes("www.bilibili.com/")
                            ? "Bilibili"
                            : "HTTPS"}{" "}
                        {owner &&
                          "· " +
                            t(e.shared ? "watch.shared" : "watch.personal")}
                      </small>
                    </button>
                    {owner && (
                      <button
                        className="watch-remove"
                        aria-label={t("watch.remove") + " " + e.title}
                        onClick={() =>
                          send({
                            type: "stage-action",
                            action: "remove",
                            value: e.id,
                          })
                        }
                      >
                        ×
                      </button>
                    )}
                  </li>
                ))}
            </ol>
            {!queue.length && (
              <p className="watch-hint">{t("watch.noQueue")}</p>
            )}
            {filter &&
              !queue.some((e) =>
                e.title.toLowerCase().includes(filter.trim().toLowerCase()),
              ) && <p className="watch-hint">{t("watch.noResults")}</p>}
            {owner && queue.length > 0 && (
              <footer>
                <button
                  onClick={() => {
                    if (confirm) {
                      send({ type: "stage-action", action: "clear" });
                      setConfirm(false);
                    } else setConfirm(true);
                  }}
                >
                  {t(confirm ? "watch.confirmClear" : "watch.clear")}
                </button>
                {confirm && (
                  <button onClick={() => setConfirm(false)}>
                    {t("watch.cancel")}
                  </button>
                )}
              </footer>
            )}
          </div>
        ) : tab === "chat" ? (
          chat && <WatchChat chat={chat} />
        ) : (
          <ul className="watch-members">
            {labelParticipantNames(members).map((m) => (
              <li key={m.peerId}>{m.label}</li>
            ))}
          </ul>
        )}
      </aside>
      {open && (
        <WatchLibrary
          folder={folder}
          account={account}
          setAccount={(v) => {
            setAccount(v);
            if (!v && owner) send({ type: "stage-action", action: "unshare" });
          }}
          owner={owner}
          roomSize={queue.length}
          send={send}
          close={() => setOpen(false)}
        />
      )}
    </section>
  );
}
