import type { ReactNode } from "react";
import { InventoryApp } from "@/components/inventory-app";

export default function WorkspaceLayout({ children }: { children: ReactNode }) {
  return <InventoryApp>{children}</InventoryApp>;
}
