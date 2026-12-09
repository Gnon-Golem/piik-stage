import { useId, useRef } from "react";
import type { ParticipantPresenceEntry } from "../../../shared/protocol";
import { labelParticipantNames } from "../../lib/viewer-presence";
import type { PresenterState } from "../../pages/PresenterStage";
import { useCopy } from "../../ui/copy";
import { Glyph } from "../../ui/icons";
import { useAnchoredPopover } from "./use-anchored-popover";

export function PresenterControl({
  state,
  members,
  assign,
  setMode,
}: {
  state: PresenterState | null;
  members: readonly ParticipantPresenceEntry[];
  setMode?: (mode: string) => void;
  assign?: (peer: string) => void;
}) {
  const { t, vis } = useCopy();
  const trigger = useRef<HTMLButtonElement>(null);
  const menu = useRef<HTMLDivElement>(null);
  const id = useId();
  useAnchoredPopover(trigger, menu, { maxHeight: 360 });
  const people = labelParticipantNames(members);
  const current = people.find((member) => member.peerId === state?.peerId);
  const mode = state?.mode ?? "single";
  const caption =
    mode === "watch"
      ? t("stage.watch")
      : mode === "multi"
        ? t("stage.multi")
        : [t("room.presenter"), current?.label].filter(Boolean).join(" · ");
  const content = (
    <>
      <Glyph name="cast" size={16} />
      <span className={vis ? "visually-hidden" : "lr-cap lr-presenter-name"}>
        {caption}
      </span>
    </>
  );
  if (!assign)
    return (
      <span className="lr-leds" role="status" title={caption}>
        {content}
      </span>
    );
  return (
    <>
      <button
        ref={trigger}
        type="button"
        className="lr-btn is-compact"
        title={caption}
        disabled={!state || !people.length}
        popoverTarget={id}
        aria-haspopup="dialog"
        aria-controls={id}
      >
        {content}
        <Glyph name="chevron" size={12} />
      </button>
      <div
        ref={menu}
        id={id}
        popover="auto"
        role="dialog"
        aria-label={t("room.presenter")}
        className="lr-language-menu"
        onToggle={(event) => {
          if (event.newState === "open")
            (
              menu.current?.querySelector<HTMLButtonElement>(
                'button[aria-pressed="true"]',
              ) ?? menu.current?.querySelector<HTMLButtonElement>("button")
            )?.focus();
        }}
      >
        {(["single", "multi", "watch"] as const).map((value, index) => (
          <button
            key={value}
            type="button"
            aria-pressed={mode === value}
            onClick={() => {
              setMode?.(value);
              menu.current?.hidePopover();
              trigger.current?.focus();
            }}
          >
            <Glyph name="cast" size={16} />
            <span>
              {[t("stage.single"), t("stage.multi"), t("stage.watch")][index]}
            </span>
            <Glyph
              name="check"
              size={16}
              className={mode === value ? "" : "is-unselected"}
            />
          </button>
        ))}
        {mode === "single" && <hr />}
        {mode === "single" &&
          people.map((member) => {
            const selected = member.peerId === current?.peerId;
            return (
              <button
                type="button"
                key={member.peerId}
                aria-pressed={selected}
                onClick={() => {
                  menu.current?.hidePopover();
                  trigger.current?.focus();
                  if (!selected) assign(member.peerId);
                }}
              >
                <span className="lr-language-mark">
                  <Glyph name="users" size={16} />
                </span>
                <span>{member.label}</span>
                <Glyph
                  name="check"
                  size={16}
                  className={selected ? "" : "is-unselected"}
                />
              </button>
            );
          })}
      </div>
    </>
  );
}
