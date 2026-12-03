export type Role = "warehouse_admin" | "branch_staff";
export type Status = "requested" | "approved" | "shipped" | "received" | "cancelled";
export type Action = "approve" | "ship" | "receive" | "cancel";

export interface User {
  id: number;
  name: string;
  email: string;
  role: Role;
  location_id?: number;
  location_name?: string;
}

export interface Location {
  id: number;
  name: string;
  code: string;
  kind: "warehouse" | "branch";
}

export interface Stock {
  location_id: number;
  product_id: number;
  sku: string;
  product_name: string;
  unit: string;
  physical: number;
  reserved: number;
  available: number;
}

export interface Item {
  product_id: number;
  sku: string;
  product_name: string;
  unit: string;
  quantity: number;
}

export interface Transfer {
  id: number;
  reference: string;
  status: Status;
  source_id: number;
  source_name: string;
  destination_id: number;
  destination_name: string;
  requested_by: number;
  requested_by_name: string;
  note: string;
  created_at: string;
  updated_at: string;
  items: Item[];
}

export interface TransferDetail {
  transfer: Transfer;
  history: { status: Status; user_id: number; user_name: string; created_at: string }[];
  mutations: {
    id: number;
    kind: "reserve" | "ship" | "receive" | "release";
    location_id: number;
    location_name: string;
    product_id: number;
    sku: string;
    product_name: string;
    quantity: number;
    physical_delta: number;
    reserved_delta: number;
    user_id: number;
    user_name: string;
    created_at: string;
  }[];
}

export const STATUS_LABEL: Record<Status, string> = {
  requested: "Diajukan",
  approved: "Disetujui",
  shipped: "Dikirim",
  received: "Diterima",
  cancelled: "Dibatalkan",
};

export const ACTION_LABEL: Record<Action, string> = {
  approve: "Setujui transfer",
  ship: "Tandai dikirim",
  receive: "Konfirmasi penerimaan",
  cancel: "Batalkan transfer",
};

export const ACTION_DESCRIPTION: Record<Action, string> = {
  approve: "Jumlah yang diajukan akan dicadangkan dari stok tersedia Gudang Pusat.",
  ship: "Stok fisik dan stok cadangan Gudang Pusat akan berkurang.",
  receive: "Pastikan barang sudah diterima. Jumlah yang dikirim akan ditambahkan ke stok fisik cabang.",
  cancel: "Transfer akan dibatalkan. Jika ada stok yang dicadangkan, stok tersebut akan dilepas.",
};

export const MUTATION_LABEL = {
  reserve: "Pencadangan",
  ship: "Pengiriman",
  receive: "Penerimaan",
  release: "Pelepasan cadangan",
};

export const DEMO_PASSWORD = "Demo123!";
export const DEMO_ACCOUNTS = [
  { name: "Admin Gudang", email: "gudang@demo.local", location: "Gudang Pusat", icon: "warehouse" },
  { name: "Staf Jakarta", email: "jakarta@demo.local", location: "Cabang Jakarta", icon: "pin" },
  { name: "Staf Bandung", email: "bandung@demo.local", location: "Cabang Bandung", icon: "pin" },
] as const;

export const formatNumber = new Intl.NumberFormat("id-ID").format;

const date = new Intl.DateTimeFormat("id-ID", {
  day: "numeric", month: "short", year: "numeric", timeZone: "Asia/Jakarta",
});

const dateTime = new Intl.DateTimeFormat("id-ID", {
  day: "numeric", month: "short", year: "numeric",
  hour: "2-digit", minute: "2-digit", timeZone: "Asia/Jakarta",
});

export const formatDate = (iso: string) => date.format(new Date(iso));
export const formatDateTime = (iso: string) => `${dateTime.format(new Date(iso))} WIB`;

export function formatDelta(value: number) {
  if (!value) return "—";
  return `${value > 0 ? "+" : "−"}${formatNumber(Math.abs(value))}`;
}

export class ApiError extends Error {
  constructor(message: string, public readonly status: number) {
    super(message);
  }
}

export async function api<T>(path: string, token?: string, options: RequestInit = {}): Promise<T> {
  const headers = new Headers(options.headers);
  if (token) headers.set("Authorization", `Bearer ${token}`);
  if (options.body) headers.set("Content-Type", "application/json");

  let response: Response;
  try {
    response = await fetch(`/api/${path}`, { ...options, headers, cache: "no-store" });
  } catch (error) {
    if (options.signal?.aborted) throw error;
    throw new Error("Koneksi terputus. Coba lagi.");
  }

  const data = await response.json().catch(() => null);
  if (!response.ok) {
    throw new ApiError(data?.message ?? "Permintaan gagal. Coba lagi.", response.status);
  }
  return data as T;
}
