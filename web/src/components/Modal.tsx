import { ReactNode, useEffect, useRef } from "react";

// Modal zeigt Inhalt in einem großen Overlay (~80% des Bildschirms). Schließt
// per Escape, Klick auf den Hintergrund oder den Schließen-Button.
export function Modal({ onClose, children }: { onClose: () => void; children: ReactNode }) {
  useEffect(() => {
    const onKey = (e: KeyboardEvent) => { if (e.key === "Escape") onClose(); };
    window.addEventListener("keydown", onKey);
    return () => window.removeEventListener("keydown", onKey);
  }, [onClose]);

  // Mausrad über dem abgedunkelten Hintergrund darf die Seite dahinter nicht scrollen;
  // die Seite selbst bleibt gesperrt, solange das Fenster offen ist.
  const backdrop = useRef<HTMLDivElement>(null);
  useEffect(() => {
    const el = backdrop.current;
    const onWheel = (e: WheelEvent) => { if (!(e.target as Element).closest?.(".modal-body")) e.preventDefault(); };
    el?.addEventListener("wheel", onWheel, { passive: false });
    const prev = document.body.style.overflow;
    document.body.style.overflow = "hidden";
    return () => { el?.removeEventListener("wheel", onWheel); document.body.style.overflow = prev; };
  }, []);

  return (
    <div ref={backdrop} className="modal-backdrop" onClick={onClose}>
      <div className="modal-panel" onClick={(e) => e.stopPropagation()}>
        <button className="modal-close" onClick={onClose} aria-label="Schließen">✕</button>
        <div className="modal-body">{children}</div>
      </div>
    </div>
  );
}
