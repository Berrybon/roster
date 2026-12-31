// Schlichte Linien-Symbole (24er-Raster, 2 px Strich) für die Seitenleiste.
// Bewusst inline statt Icon-Bibliothek: keine zusätzliche Abhängigkeit.
const PATHS: Record<string, string[]> = {
  dashboard: ["M3 3h7v7H3z", "M14 3h7v7h-7z", "M14 14h7v7h-7z", "M3 14h7v7H3z"],
  devices: ["M3 4h18v12H3z", "M8 20h8", "M12 16v4"],
  patches: ["M12 3v12", "M7 10l5 5 5-5", "M4 19h16"],
  security: ["M12 3l8 3v6c0 5-3.5 8-8 9-4.5-1-8-4-8-9V6z", "M9 12l2 2 4-4"],
  vulns: ["M12 3l8 3v6c0 5-3.5 8-8 9-4.5-1-8-4-8-9V6z", "M12 8v5", "M12 16h.01"],
  policies: ["M3 6l2 2 3-3", "M3 13l2 2 3-3", "M11 6h10", "M11 13h10", "M11 19h10", "M4 19h3"],
  scripts: ["M4 17l6-5-6-5", "M12 19h8"],
  flows: ["M4 4h6v6H4z", "M14 14h6v6h-6z", "M7 10v4a3 3 0 0 0 3 3h4"],
  bulk: ["M12 3l9 5-9 5-9-5z", "M3 13l9 5 9-5", "M3 17l9 5 9-5"],
  todos: ["M9 6h12", "M9 12h12", "M9 18h12", "M3 6l1.5 1.5L7 5", "M3 12l1.5 1.5L7 11", "M3 18l1.5 1.5L7 17"],
  tags: ["M3 12V4a1 1 0 0 1 1-1h8l9 9-9 9z", "M8 8h.01"],
  netscan: ["M10 3h4v4h-4z", "M3 17h4v4H3z", "M17 17h4v4h-4z", "M12 7v5", "M5 17v-3h14v3"],
  settings: ["M12 15a3 3 0 1 0 0-6 3 3 0 0 0 0 6z", "M19.4 15a1.7 1.7 0 0 0 .3 1.8l.1.1a2 2 0 1 1-2.8 2.8l-.1-.1a1.7 1.7 0 0 0-1.8-.3 1.7 1.7 0 0 0-1 1.5V21a2 2 0 1 1-4 0v-.1a1.7 1.7 0 0 0-1.1-1.5 1.7 1.7 0 0 0-1.8.3l-.1.1a2 2 0 1 1-2.8-2.8l.1-.1a1.7 1.7 0 0 0 .3-1.8 1.7 1.7 0 0 0-1.5-1H3a2 2 0 1 1 0-4h.1a1.7 1.7 0 0 0 1.5-1.1 1.7 1.7 0 0 0-.3-1.8l-.1-.1a2 2 0 1 1 2.8-2.8l.1.1a1.7 1.7 0 0 0 1.8.3H9a1.7 1.7 0 0 0 1-1.5V3a2 2 0 1 1 4 0v.1a1.7 1.7 0 0 0 1 1.5 1.7 1.7 0 0 0 1.8-.3l.1-.1a2 2 0 1 1 2.8 2.8l-.1.1a1.7 1.7 0 0 0-.3 1.8V9a1.7 1.7 0 0 0 1.5 1H21a2 2 0 1 1 0 4h-.1a1.7 1.7 0 0 0-1.5 1z"],
  logout: ["M9 21H5a2 2 0 0 1-2-2V5a2 2 0 0 1 2-2h4", "M16 17l5-5-5-5", "M21 12H9"],
  categories: ["M3 3h7v7H3z", "M14 3h7v7h-7z", "M3 14h7v7H3z", "M17.5 14v7", "M14 17.5h7"],
  left: ["M15 18l-6-6 6-6"],
  right: ["M9 18l6-6-6-6"],
};

export function NavIcon({ name, size = 18 }: { name: keyof typeof PATHS | string; size?: number }) {
  return (
    <svg className="nav-icon" width={size} height={size} viewBox="0 0 24 24" fill="none" stroke="currentColor"
      strokeWidth={1.8} strokeLinecap="round" strokeLinejoin="round" aria-hidden="true">
      {(PATHS[name] ?? []).map((d, i) => <path key={i} d={d} />)}
    </svg>
  );
}
