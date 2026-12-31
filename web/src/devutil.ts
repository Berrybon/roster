import type { Device } from "./types";

// Kleine Helfer für Geräteanzeige und -export (ohne React-Abhängigkeit).

// isPrivateIPv4 erkennt interne Adressen (RFC1918, Link-Local, Loopback, CGNAT).
function isPrivateIPv4(ip: string): boolean {
  const p = ip.split(".").map(Number);
  if (p.length !== 4 || p.some((n) => Number.isNaN(n))) return true;
  const [a, b] = p;
  if (a === 10 || a === 127) return true;
  if (a === 172 && b >= 16 && b <= 31) return true;
  if (a === 192 && b === 168) return true;
  if (a === 169 && b === 254) return true; // Link-Local
  if (a === 100 && b >= 64 && b <= 127) return true; // CGNAT
  return false;
}

// Container-/Virtualisierungs-Brücken (Docker, libvirt, Kubernetes-CNI …): deren
// Adressen sind für die Übersicht nur Rauschen. Proxmox-vmbr bleibt sichtbar.
const VIRTUAL_IF = /^(docker\d*|br-[0-9a-f]{6,}|virbr|lxcbr|lxdbr|cni|flannel|cali|vxlan|podman|kube-|cilium|weave|tunl)/;

function ipsOf(i: { ipv4: string }): string[] {
  return (i.ipv4 || "").split(",").map((s) => s.trim()).filter(Boolean);
}

// primaryIPv4 liefert die IPv4 der Schnittstelle mit der Standardroute (Agent ab
// 0.45.0); sonst bevorzugt die erste öffentliche, sonst die erste interne Adresse
// außerhalb von Container-Brücken.
export function primaryIPv4(d: Device): string {
  const ifs = d.interfaces ?? [];
  const prim = ifs.find((i) => i.primary && ipsOf(i).length);
  if (prim) return ipsOf(prim)[0];
  const real = ifs.filter((i) => !VIRTUAL_IF.test(i.name)).flatMap(ipsOf);
  const all = real.length ? real : ifs.flatMap(ipsOf);
  return all.find((ip) => !isPrivateIPv4(ip)) ?? all[0] ?? "—";
}

// otherIPv4 liefert die übrigen IPv4-Adressen (ohne Container-Brücken), etwa
// SAN-, Backup- oder zweite LAN-Schnittstelle.
export function otherIPv4(d: Device): string[] {
  const p = primaryIPv4(d);
  return (d.interfaces ?? []).filter((i) => !VIRTUAL_IF.test(i.name)).flatMap(ipsOf).filter((ip) => ip !== p);
}

export function formatBytes(n: number): string {
  if (!n) return "—";
  const gb = n / 1024 ** 3;
  return gb >= 1 ? `${gb.toFixed(1)} GB` : `${(n / 1024 ** 2).toFixed(0)} MB`;
}
