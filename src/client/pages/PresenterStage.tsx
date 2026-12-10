import { useCopy } from "../ui/copy";
import { lazy, Suspense } from "react";
import type {
  ClientMessage,
  ParticipantPresenceEntry,
  ServerMessage,
} from "../../shared/protocol";
import type { RoomInteractionSession } from "../lib/room-interactions";
import { labelParticipantNames } from "../lib/viewer-presence";
import { WatchStage } from "./WatchStage";

const Host = lazy(() =>
  import("./HostPage").then((m) => ({ default: m.HostPage })),
);
const Viewer = lazy(() =>
  import("./ViewerPage").then((m) => ({ default: m.ViewerPage })),
);
export type PresenterState = Extract<
  ServerMessage,
  { type: "presenter-state" }
>;
export type StageSend = (
  command: Extract<ClientMessage, { type: "stage-action" }>,
) => void;

export function PresenterStage({
  state,
  launchedByClient,
  sfu,
  sfuOnly,
  owner,
  members,
  send,
  chat,
}: {
  state: PresenterState | null;
  launchedByClient: boolean;
  sfu: boolean;
  sfuOnly: boolean;
  owner: boolean;
  members: readonly ParticipantPresenceEntry[];
  send: StageSend;
  chat: RoomInteractionSession | null;
}) {
  const { t } = useCopy();
  if (state?.mode === "watch")
    return (
      <WatchStage state={state} members={members} owner={owner} send={send} chat={chat} />
    );
  const sources = state?.sources ?? [];
  const multi = state?.mode === "multi";
  const publishing = sources.some((source) => source.role === "host");
  const people = labelParticipantNames(members);
  return (
    <section className="presenter-stage" aria-label={t("stage.window")}>
      {multi && (
        <div className="stage-strip">
          <button
            className="lr-btn is-compact"
            disabled={!publishing && sources.length >= 4}
            onClick={() =>
              send({
                type: "stage-action",
                action: publishing ? "withdraw" : "publish",
              })
            }
          >
            {publishing ? t("stage.withdraw") : t("stage.publish")}
          </button>
        </div>
      )}
      <div className={multi ? "stage-screens" : undefined}>
        {sources.map((source) => {
          const main = source.peerId === state?.peerId;
          const name =
            people.find((member) => member.peerId === source.peerId)?.label ??
            t("stage.member");
          return (
            <div
              className={"presenter-picture" + (main ? " is-main" : "")}
              key={source.roomId}
            >
              {multi && (
                <div className="stage-caption">
                  <span>
                    {name}
                    {main && " · " + t("stage.main")}
                  </span>
                  {!main && owner && (
                    <button
                      className="lr-btn is-compact"
                      onClick={() =>
                        send({
                          type: "stage-action",
                          action: "main",
                          value: source.peerId,
                        })
                      }
                    >
                      {t("stage.selectMain")}
                    </button>
                  )}
                </div>
              )}
              <Suspense
                fallback={<p role="status">{t("stage.connectMedia")}</p>}
              >
                {source.role === "host" ? (
                  <Host
                    pictureRoom={{
                      roomId: source.roomId,
                      hostToken: source.ticket,
                      canonicalUrl: location.origin,
                      inviteUrl: null,
                      codeEntryPolicy: "private",
                    }}
                    hostRoomSessionAvailable
                    launchedByClient={launchedByClient}
                    sfuAvailable={sfu}
                    sfuOnly={sfuOnly}
                  />
                ) : (
                  <Viewer
                    pictureOnly
                    pictureAudible={main}
                    roomId={source.roomId}
                    viewerGrant={source.ticket}
                    launchedByClient={launchedByClient}
                  />
                )}
              </Suspense>
            </div>
          );
        })}
      </div>
      {!sources.length && (
        <p role="status">
          {state ? t("stage.noScreen") : t("stage.connectRoom")}
        </p>
      )}
    </section>
  );
}
