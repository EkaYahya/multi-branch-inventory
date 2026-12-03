import { notFound } from "next/navigation";

export default async function InventoryPage({ params }: { params: Promise<{ section?: string[] }> }) {
  const { section = [] } = await params;
  const path = section.join("/");

  if (path && path !== "stok" && !/^transfer(?:\/baru|\/[1-9]\d*)?$/.test(path)) notFound();

  return null;
}
