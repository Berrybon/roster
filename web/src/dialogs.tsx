import { useEffect, useRef, useState } from "react";
import { useI18n } from "./i18n";

// Eigene Rückfrage-/Eingabe-/Hinweis-Dialoge statt window.confirm/prompt/alert.
// Hintergrund: Hat der Nutzer im Browser einmal „Weitere Dialoge verhindern“ angehakt,
// beantwortet Chrome confirm() stumm mit „Abbrechen“, prompt() mit null, und alert()
// erscheint nicht mehr. Knöpfe wie Löschen/Neustart/Installieren wirkten dann tot.
// Deshalb gilt hier: window.confirm/prompt/alert im Frontend nicht verwenden.

type Req =
  | { kind: "confirm"; message: string; danger?: boolean; okLabel?: string; resolve: (v: boolean) => void }
  | { kind: "prompt"; message: string; value: string; resolve: (v: string | null) => void }
  | { kind: "alert"; message: string; resolve: () => void };

let queue: Req[] = [];
const listeners = new Set<() => void>();
const emit = () => listeners.forEach((l) => l());
const push = (r: Req) => { queue = [...queue, r]; emit(); };

/** Rückfrage; true bei „OK“. */
export function ask(message: string, opts?: { danger?: boolean; okLabel?: string }): Promise<boolean> {
  return new Promise((resolve) => push({ kind: "confirm", message, danger: opts?.danger, okLabel: opts?.okLabel, resolve }));
}
/** Texteingabe; null bei „Abbrechen“. */
export function askText(message: string, value = ""): Promise<string | null> {
  return new Promise((resolve) => push({ kind: "prompt", message, value, resolve }));
}
/** Hinweis mit „OK“. */
export function notify(message: string): Promise<void> {
  return new Promise((resolve) => push({ kind: "alert", message, resolve }));
}

export function DialogHost() {
  const { t } = useI18n();
  const [, force] = useState(0);
  useEffect(() => {
    const l = () => force((n) => n + 1);
    listeners.add(l);
    return () => { listeners.delete(l); };
  }, []);
  const cur = queue[0];
  const [text, setText] = useState("");
  const input = useRef<HTMLInputElement>(null);
  const okBtn = useRef<HTMLButtonElement>(null);
  useEffect(() => {
    if (!cur) return;
    if (cur.kind === "prompt") { setText(cur.value); setTimeout(() => input.current?.select(), 0); }
    else setTimeout(() => okBtn.current?.focus(), 0);
  }, [cur]);
  if (!cur) return null;

  const close = (ok: boolean) => {
    queue = queue.slice(1);
    if (cur.kind === "confirm") cur.resolve(ok);
    else if (cur.kind === "prompt") cur.resolve(ok ? text : null);
    else cur.resolve();
    emit();
  };

  return (
    <div className="dialog-backdrop" onMouseDown={(e) => { if (e.target === e.currentTarget) close(false); }}
      onKeyDown={(e) => { if (e.key === "Escape") { e.stopPropagation(); close(false); } }}>
      <form className="dialog-box" role="dialog" aria-modal="true" onSubmit={(e) => { e.preventDefault(); close(true); }}>
        <p className="dialog-msg">{cur.message}</p>
        {cur.kind === "prompt" && (
          <input ref={input} autoFocus style={{ width: "100%" }} value={text} onChange={(e) => setText(e.target.value)} />
        )}
        <div className="dialog-actions">
          {cur.kind !== "alert" && <button type="button" className="btn ghost" onClick={() => close(false)}>{t("Abbrechen")}</button>}
          <button ref={okBtn} type="submit" className={`btn ${cur.kind === "confirm" && cur.danger ? "danger" : "primary"}`}>
            {cur.kind === "confirm" && cur.okLabel ? cur.okLabel : t("OK")}
          </button>
        </div>
      </form>
    </div>
  );
}
