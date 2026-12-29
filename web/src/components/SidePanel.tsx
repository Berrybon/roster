import { createContext, ReactNode, useContext } from "react";
import { createPortal } from "react-dom";

// Platz für eine seitenspezifische zweite Leiste direkt neben der Navigation
// (z. B. Gerätekategorien). Das Layout stellt das Ziel-Element bereit.
export const SidePanelSlot = createContext<HTMLElement | null>(null);

export function SidePanel({ children }: { children: ReactNode }) {
  const slot = useContext(SidePanelSlot);
  return slot ? createPortal(children, slot) : null;
}
