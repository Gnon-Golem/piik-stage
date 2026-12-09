import { useCopy } from "../../ui/copy";
import { Glyph } from "../../ui/icons";
import dome from "../../assets/planetarium.webp";
import smallDome from "../../assets/planetarium-small.webp";
import emblem from "../../assets/observatory.svg";

export function ObservatoryMark() {
  return <img className="sky-mark" src={emblem} alt="" width="34" height="34" />;
}

export function ObservatoryHero() {
  const { t } = useCopy();
  return <section className="sky-hero" aria-labelledby="sky-title">
    <picture>
      <source media="(max-width: 680px)" srcSet={smallDome} />
      <img className="sky-art" src={dome} alt={t("sky.artAlt")} fetchPriority="high" />
    </picture>
    <div className="sky-hero-copy">
      <p className="sky-kicker"><span aria-hidden="true">✦</span>{t("sky.address")}</p>
      <h1 id="sky-title">星空共赏</h1>
      <p className="sky-intro">{t("sky.intro")}</p>
    </div>
    <span className="sky-art-caption">{t("sky.caption")}</span>
  </section>;
}

export function LobbyActions({ create, busy }: { create: () => void; busy: boolean }) {
  const { t } = useCopy();
  return <nav className="sky-admission" aria-label={t("sky.lobby")}>
    <button className="sky-ticket sky-create" type="button" disabled={busy} onClick={create}>
      <span className="sky-ticket-icon"><Glyph name="cast" size={23}/></span>
      <span className="sky-ticket-copy"><strong>{t("sky.create")}</strong><small>{t("sky.createHint")}</small></span>
      <Glyph name="arrowRight" size={21} />
    </button>
    <a className="sky-ticket" href="/join">
      <span className="sky-ticket-icon"><Glyph name="door" size={23}/></span>
      <span className="sky-ticket-copy"><strong>{t("sky.join")}</strong><small>{t("sky.joinHint")}</small></span>
      <Glyph name="arrowRight" size={21} />
    </a>
  </nav>;
}

export function AuditoriumHeading({ roomId }: { roomId: string }) {
  const { t } = useCopy();
  return <div className="sky-auditorium-title">
    <span className="sky-orbit" aria-hidden="true">✧</span>
    <span>{t("sky.theatre")}</span><b>{roomId}</b>
  </div>;
}
