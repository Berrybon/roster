import type { DCInfo } from "./types";

/** Anzeigenamen der FSMO-Rollen. */
export const FSMO_LABELS: Record<string, string> = {
  PDCEmulator: "PDC-Emulator",
  RIDMaster: "RID-Master",
  InfrastructureMaster: "Infrastruktur-Master",
  SchemaMaster: "Schema-Master",
  DomainNamingMaster: "Domänennamen-Master",
};

/** Kurzbeschreibung eines DCs für Spalte/Tooltip: „Domänencontroller (RODC) · corp.local“. */
export function dcSummary(dc: DCInfo, t: (s: string) => string): string {
  const parts = [t(dc.read_only ? "Schreibgeschützter DC" : "Domänencontroller") + (dc.kind === "samba" ? " (Samba)" : "")];
  if (dc.domain) parts.push(dc.domain);
  if (dc.site) parts.push(t("Standort") + " " + dc.site);
  return parts.join(" · ");
}
