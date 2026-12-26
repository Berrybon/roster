import { useQuery } from "@tanstack/react-query";
import { api } from "../api";
import { useI18n } from "../i18n";
import { relTime } from "./StatusBadge";

interface EnrolledDevice { id: string; hostname: string; os: string; enrolled_at: string }

// EnrollWatcher zeigt im Token-Fenster, welche Agents sich mit dem gerade erzeugten
// Enrollment-Token verbunden haben – man muss das Fenster nicht verlassen, um zu prüfen,
// ob die Installation geklappt hat. Fragt alle 4 s nach, solange das Fenster offen ist.
export function EnrollWatcher({ tokenId }: { tokenId: string }) {
  const { t } = useI18n();
  const { data } = useQuery({
    queryKey: ["enroll-devices", tokenId],
    queryFn: () => api.get<EnrolledDevice[]>(`/enrollment-tokens/${tokenId}/devices`),
    refetchInterval: 4000,
  });
  const devs = data ?? [];
  return (
    <div className="enroll-watch" aria-live="polite">
      {devs.length === 0 ? (
        <span className="muted small"><span className="spinner-dot" /> {t("Warte auf den Agent … sobald er sich meldet, erscheint er hier.")}</span>
      ) : (
        <>
          <strong className="small">✓ {t("Verbunden ({n})", { n: devs.length })}</strong>
          <ul>
            {devs.map((d) => (
              <li key={d.id}>
                <span className="badge badge-online">● {d.hostname || "(unbenannt)"}</span>{" "}
                <span className="muted small">{d.os} · {relTime(d.enrolled_at)}</span>
              </li>
            ))}
          </ul>
        </>
      )}
    </div>
  );
}
