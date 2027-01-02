import { useState } from "react";
import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { useNavigate } from "react-router-dom";
import { api } from "../api";
import { ask } from "../dialogs";
import { useI18n } from "../i18n";
import type { DeviceTodo } from "../types";
import { relTime } from "./StatusBadge";

// Geräte-Merkliste: gemeinsame To-dos je Gerät mit Notiz und optionaler Fälligkeit.

const today = () => new Date().toISOString().slice(0, 10);

function DueBadge({ due, done }: { due?: string; done?: boolean }) {
  const { t } = useI18n();
  if (!due) return null;
  const late = !done && due < today();
  const isToday = !done && due === today();
  return (
    <span className={`badge ${late ? "badge-offline" : isToday ? "badge-warn" : "badge-unknown"}`} title={t("Fällig")}>
      {late ? t("überfällig") + " · " : isToday ? t("heute") + " · " : ""}{new Date(due + "T00:00:00").toLocaleDateString()}
    </span>
  );
}

// useTodoMutations bündelt Abhaken/Ändern/Löschen und lädt danach Liste und Geräte neu.
function useTodoMutations() {
  const qc = useQueryClient();
  const refresh = () => {
    qc.invalidateQueries({ queryKey: ["todos"] });
    qc.invalidateQueries({ queryKey: ["device"] });
    qc.invalidateQueries({ queryKey: ["devices"] });
  };
  const patch = useMutation({
    mutationFn: ({ id, body }: { id: string; body: Partial<DeviceTodo> & { done?: boolean } }) => api.patch<DeviceTodo>(`/todos/${id}`, body),
    onSuccess: refresh,
  });
  const del = useMutation({ mutationFn: (id: string) => api.del(`/todos/${id}`), onSuccess: refresh });
  return { patch, del, refresh };
}

function TodoEditor({ initial, onSave, onCancel, busy }: { initial?: DeviceTodo; onSave: (note: string, due: string) => void; onCancel?: () => void; busy: boolean }) {
  const { t } = useI18n();
  const [note, setNote] = useState(initial?.note ?? "");
  const [due, setDue] = useState(initial?.due_date ?? "");
  return (
    <div className="todo-editor">
      <textarea className="notes-input" style={{ minHeight: 60 }} autoFocus value={note} placeholder={t("Was ist an diesem Gerät zu tun?")}
        onChange={(e) => setNote(e.target.value)}
        onKeyDown={(e) => { if (e.key === "Enter" && (e.ctrlKey || e.metaKey) && note.trim()) onSave(note, due); }} />
      <div className="inline-form" style={{ marginTop: 6 }}>
        <label className="muted small">{t("Fällig am")} <input type="date" value={due} onChange={(e) => setDue(e.target.value)} /></label>
        <span className="spacer" />
        {onCancel && <button className="btn ghost sm" onClick={onCancel}>{t("Abbrechen")}</button>}
        <button className="btn primary sm" disabled={busy || !note.trim()} onClick={() => onSave(note, due)}>{t("Speichern")}</button>
      </div>
    </div>
  );
}

export function TodoRow({ td, canOperate, showDevice, actions = !showDevice }: { td: DeviceTodo; canOperate: boolean; showDevice?: boolean; actions?: boolean }) {
  const { t } = useI18n();
  const nav = useNavigate();
  const { patch, del } = useTodoMutations();
  const [editing, setEditing] = useState(false);
  const done = !!td.done_at;
  if (editing) {
    return (
      <li className="todo-item">
        <TodoEditor initial={td} busy={patch.isPending}
          onSave={(note, due) => patch.mutate({ id: td.id, body: { note, due_date: due } }, { onSuccess: () => setEditing(false) })}
          onCancel={() => setEditing(false)} />
      </li>
    );
  }
  return (
    <li className={`todo-item${done ? " todo-done" : ""}`}>
      <input type="checkbox" checked={done} disabled={!canOperate || patch.isPending} title={done ? t("Wieder öffnen") : t("Erledigt")}
        onChange={(e) => patch.mutate({ id: td.id, body: { done: e.target.checked } })} />
      <div className="todo-main">
        {showDevice && <button className="btn-link link-strong" onClick={() => nav(`/devices/${td.device_id}`)}>{td.hostname || td.device_id}</button>}
        {showDevice && actions && (td.client_name || td.site_name) && <span className="muted small"> · {[td.client_name, td.site_name].filter(Boolean).join(" › ")}</span>}
        <div className="todo-note">{td.note}</div>
        <div className="muted small">
          <DueBadge due={td.due_date} done={done} />{td.due_date ? " · " : ""}
          {done
            ? t("erledigt {when} von {who}", { when: relTime(td.done_at!), who: td.done_by || "—" })
            : t("{when} von {who}", { when: relTime(td.created_at), who: td.created_by || "—" })}
        </div>
      </div>
      {canOperate && actions && (
        <span className="todo-actions">
          {!done && <button className="btn ghost sm" title={t("Bearbeiten")} onClick={() => setEditing(true)}>✎</button>}
          <button className="btn ghost sm" title={t("Löschen")} disabled={del.isPending} onClick={async () => { if (await ask(t("To-do „{note}“ löschen?", { note: td.note.length > 60 ? td.note.slice(0, 60) + "…" : td.note }), { danger: true, okLabel: t("Löschen") })) del.mutate(td.id); }}>✕</button>
        </span>
      )}
    </li>
  );
}

// DeviceTodos ist der To-do-Bereich in der Geräteübersicht.
export function DeviceTodos({ deviceId, canOperate }: { deviceId: string; canOperate: boolean }) {
  const { t } = useI18n();
  const [adding, setAdding] = useState(false);
  const [showDone, setShowDone] = useState(false);
  const { refresh } = useTodoMutations();
  const { data } = useQuery({ queryKey: ["todos", "device", deviceId], queryFn: () => api.get<DeviceTodo[]>(`/devices/${deviceId}/todos`) });
  const create = useMutation({
    mutationFn: ({ note, due }: { note: string; due: string }) => api.post<DeviceTodo>(`/devices/${deviceId}/todos`, { note, due_date: due }),
    onSuccess: () => { setAdding(false); refresh(); },
  });
  const open = (data ?? []).filter((x) => !x.done_at);
  const done = (data ?? []).filter((x) => x.done_at);
  return (
    <section className="card">
      <div className="inline-form">
        <h2 style={{ margin: 0 }}>{t("To-dos")}</h2>
        {open.length > 0 && <span className="tab-count">{open.length}</span>}
        <span className="spacer" />
        {done.length > 0 && <button className="btn ghost sm" onClick={() => setShowDone(!showDone)}>{showDone ? t("Erledigte ausblenden") : t("{n} erledigt", { n: done.length })}</button>}
        {canOperate && !adding && <button className="btn ghost sm" onClick={() => setAdding(true)}>+ {t("To-do")}</button>}
      </div>
      {adding && <div style={{ marginTop: 10 }}><TodoEditor busy={create.isPending} onSave={(note, due) => create.mutate({ note, due })} onCancel={() => setAdding(false)} /></div>}
      {create.isError && <p className="error small">{(create.error as Error).message}</p>}
      {open.length === 0 && !adding && !showDone && <p className="muted small" style={{ marginBottom: 0 }}>{t("Nichts zu tun. Mit „+ To-do“ merkst du dir Arbeit an diesem Gerät – offene Einträge erscheinen auch auf der Übersicht.")}</p>}
      <ul className="todo-list">
        {open.map((td) => <TodoRow key={td.id} td={td} canOperate={canOperate} />)}
        {showDone && done.map((td) => <TodoRow key={td.id} td={td} canOperate={canOperate} />)}
      </ul>
    </section>
  );
}

// TodoList ist die Übersichts-Kachel: alle offenen To-dos im eigenen Scope.
export function TodoList({ canOperate }: { canOperate: boolean }) {
  const { t } = useI18n();
  const { data, isLoading, isError } = useQuery({ queryKey: ["todos", "open"], queryFn: () => api.get<DeviceTodo[]>("/todos?open=1"), refetchInterval: 60_000, retry: false });
  if (isLoading) return <p className="muted small viz-empty">{t("Lädt…")}</p>;
  if (isError) return <p className="muted small viz-empty">{t("Daten konnten nicht geladen werden.")}</p>;
  if (!data || data.length === 0) return <p className="muted viz-empty">{t("Keine offenen To-dos. Einträge legst du im Gerät auf der Übersicht an.")}</p>;
  return (
    <div className="scroll-list" style={{ maxHeight: 340 }}>
      <ul className="todo-list">{data.map((td) => <TodoRow key={td.id} td={td} canOperate={canOperate} showDevice />)}</ul>
    </div>
  );
}
