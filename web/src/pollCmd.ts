import { api } from "./api";
import { gt } from "./i18n";
import type { Command } from "./types";

// cmdFinished: Der Befehl hat ein Endergebnis – ausgeführt (done), nie zugestellt
// (expired) oder ohne Rückmeldung (timeout). Die letzten beiden tragen Exit -1 und eine
// Meldung in output.
export const cmdFinished = (c: { status: string }) => c.status === "done" || c.status === "expired" || c.status === "timeout";

const sleep = (ms: number) => new Promise((r) => setTimeout(r, ms));

// pollCmd wartet auf das Ergebnis eines eingereihten Agent-Befehls (GET /commands/{id})
// – gemeinsamer Helfer für alle On-Demand-Panels (Sicherheit, Event-Log, Dateien, Fernsteuerung …).
export async function pollCmd(id: string, tries = 90): Promise<Command> {
  for (let i = 0; i < tries; i++) {
    await sleep(700);
    const cmd = await api.get<Command>(`/commands/${id}`);
    if (cmdFinished(cmd)) return cmd;
  }
  throw new Error(gt("Zeitüberschreitung – Agent offline?"));
}
