import { lazy, Suspense } from "react";
import type { ServerMessage } from "../../shared/protocol";

const Host = lazy(() => import("./HostPage").then(m => ({ default: m.HostPage })));
const Viewer = lazy(() => import("./ViewerPage").then(m => ({ default: m.ViewerPage })));
export type PresenterState = Extract<ServerMessage, { type: "presenter-state" }>;

export function PresenterStage({ state, launchedByClient, sfu, sfuOnly }: {
  state: PresenterState | null;
  launchedByClient: boolean;
  sfu: boolean;
  sfuOnly: boolean;
}) {
  return <section className="presenter-stage" aria-label="窗口共享">
    <Suspense fallback={<p role="status">正在连接画面…</p>}>
      {state?.roomId && state.ticket ? <div className="presenter-picture" key={state.ticket}>
        {state.role === "host" ? <Host pictureRoom={{
          roomId: state.roomId, hostToken: state.ticket, canonicalUrl: location.origin,
          inviteUrl: null, codeEntryPolicy: "private",
        }} hostRoomSessionAvailable launchedByClient={launchedByClient} sfuAvailable={sfu} sfuOnly={sfuOnly} />
          : <Viewer pictureOnly roomId={state.roomId} viewerGrant={state.ticket} launchedByClient={launchedByClient} />}
      </div> : <p role="status">{state ? "当前没有成员共享窗口" : "正在连接房间…"}</p>}
    </Suspense>
  </section>;
}
