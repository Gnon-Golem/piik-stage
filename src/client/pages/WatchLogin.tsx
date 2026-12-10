import { useEffect, useState } from "react";
import { QRCodeSVG } from "qrcode.react";
import { useCopy } from "../ui/copy";
import { biliAPI, type Account } from "./watch-library";

export function WatchLogin({
  connected,
}: {
  connected: (account: Account) => void;
}) {
  const { t } = useCopy();
  const [attempt, setAttempt] = useState(0);
  const [url, setURL] = useState("");
  const [status, setStatus] = useState<
    "waiting" | "scanned" | "expired" | "failed"
  >("waiting");
  useEffect(() => {
    if (!attempt) return;
    const abort = new AbortController();
    let timer: ReturnType<typeof setTimeout>;
    async function login() {
      try {
        const qr = await biliAPI<{ key: string; url: string }>(
          "/qr",
          {},
          abort.signal,
        );
        if (abort.signal.aborted) return;
        setURL(qr.url);
        async function poll() {
          try {
            const res = await biliAPI<{
              status: "ok" | "scanned" | "expired" | "waiting";
              credential?: string;
            }>("/qr", { key: qr.key }, abort.signal);
            if (abort.signal.aborted) return;
            if (res.status === "ok" && res.credential) {
              await biliAPI<{ connected: true }>(
                "/account",
                { credential: res.credential },
                abort.signal,
              );
              if (!abort.signal.aborted)
                connected({ credential: res.credential });
              return;
            }
            if (res.status === "expired" || res.status === "ok") {
              setStatus("expired");
              setURL("");
              return;
            }
            setStatus(res.status);
            timer = setTimeout(() => void poll(), 2000);
          } catch {
            if (!abort.signal.aborted) {
              setStatus("failed");
              setURL("");
            }
          }
        }
        timer = setTimeout(() => void poll(), 2000);
      } catch {
        if (!abort.signal.aborted) setStatus("failed");
      }
    }
    void login();
    return () => {
      abort.abort();
      clearTimeout(timer);
    };
  }, [attempt, connected]);
  return (
    <div className="watch-login">
      {url && <QRCodeSVG value={url} size={148} marginSize={3} />}
      {attempt > 0 && <small role="status">{t(`watch.qr.${status}`)}</small>}
      {(!attempt || status === "expired" || status === "failed") && (
        <button
          type="button"
          className="lr-btn"
          onClick={() => {
            setURL("");
            setStatus("waiting");
            setAttempt((a) => a + 1);
          }}
        >
          {t("watch.qr.login")}
        </button>
      )}
    </div>
  );
}
