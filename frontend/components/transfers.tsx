import Link from "next/link";
import { useRouter } from "next/navigation";
import { useEffect, useRef, useState, type FormEvent } from "react";
import {
  ACTION_DESCRIPTION, ACTION_LABEL, ApiError, MUTATION_LABEL, STATUS_LABEL, api,
  formatDate, formatDateTime, formatDelta, formatNumber,
  type Action, type Status, type Transfer, type TransferDetail, type User,
} from "@/lib/inventory";
import { useResource, type Resource } from "@/lib/use-resource";
import { Icon } from "./icon";
import { FormError } from "./login";
import { AlertState, EmptyState, Search, SectionHeading, StatusPill, TableLoading } from "./workspace-ui";
import type { StockResource } from "./stock";

const filters = ["all", "requested", "approved", "shipped", "received", "cancelled"] as const;

function NewTransferLink() {
  return <Link className="button button-primary" href="/transfer/baru"><Icon name="plus" size={18} />Ajukan transfer</Link>;
}

function BackToTransfers() {
  return <Link className="back-link" href="/transfer"><Icon name="arrowLeft" size={16} />Kembali ke transfer</Link>;
}

export function TransferList({ data, warehouse }: { data: Resource<{ transfers: Transfer[] }>; warehouse: boolean }) {
  const [query, setQuery] = useState("");
  const [status, setStatus] = useState<Status | "all">("all");
  const [destination, setDestination] = useState("");
  const transfers = data.data?.transfers ?? [];
  const locations = [...new Set(transfers.map((transfer) => transfer.destination_name))].sort();
  const needle = query.trim().toLowerCase();
  const results = transfers.filter((transfer) =>
    (status === "all" || transfer.status === status)
    && (!destination || transfer.destination_name === destination)
    && `${transfer.reference} ${transfer.destination_name} ${transfer.requested_by_name}`.toLowerCase().includes(needle),
  );

  return (
    <>
      <SectionHeading title="Transfer stok"
        description={warehouse ? "Pantau pengajuan dan pindahkan stok dari gudang ke cabang." : "Ajukan barang dari gudang dan pantau pengirimannya ke cabang Anda."}
        action={<div className="detail-actions">
          <button className="button button-secondary" onClick={data.refresh} disabled={data.loading}><Icon name="refresh" size={16} />Muat ulang</button>
          {!warehouse && <NewTransferLink />}
        </div>} />
      {data.error && <AlertState message={data.error} retry={data.refresh} />}
      {!data.data && data.loading && <TableLoading />}
      {data.data && <section className="panel" aria-label="Daftar transfer">
        <div className="panel-header">
          <div><h2>Daftar transfer</h2><p>{formatNumber(transfers.length)} transfer tercatat</p></div>
          <div className="table-filters">
            <Search value={query} onChange={setQuery} placeholder="Cari referensi atau cabang" />
            {warehouse && locations.length > 1 && <label className="select-field location-select">
              <Icon name="pin" size={16} />
              <select value={destination} aria-label="Filter cabang tujuan" onChange={(event) => setDestination(event.target.value)}>
                <option value="">Semua cabang</option>
                {locations.map((name) => <option value={name} key={name}>{name}</option>)}
              </select>
              <Icon name="chevronDown" size={14} />
            </label>}
          </div>
        </div>
        <div className="status-filters" aria-label="Filter status">
          {filters.map((option) => <button type="button" key={option} aria-pressed={status === option}
            className={status === option ? "filter-tab active" : "filter-tab"}
            onClick={() => setStatus(option)}>{option === "all" ? "Semua" : STATUS_LABEL[option]}</button>)}
        </div>
        {results.length ? <div className="table-scroll transfer-table-scroll">
          <table className="data-table transfer-table">
            <thead><tr><th scope="col">Referensi</th><th scope="col" className="transfer-desktop-col">Cabang tujuan</th><th scope="col" className="transfer-desktop-col">Diajukan</th><th scope="col" className="numeric transfer-desktop-col">Produk</th><th scope="col">Status</th><th scope="col"><span className="sr-only">Aksi</span></th></tr></thead>
            <tbody>
              {results.map((transfer) => <tr key={transfer.id}>
                <th scope="row">
                  <Link className="reference" href={`/transfer/${transfer.id}`}>{transfer.reference}</Link>
                  <small className="table-subtitle transfer-desktop-col">{transfer.requested_by_name}</small>
                  <small className="table-subtitle transfer-mobile-meta">{transfer.destination_name} · {formatDate(transfer.created_at)}</small>
                </th>
                <td className="transfer-desktop-col">{transfer.destination_name}</td>
                <td className="text-muted transfer-desktop-col">{formatDate(transfer.created_at)}</td>
                <td className="numeric transfer-desktop-col">{formatNumber(transfer.items.length)}</td>
                <td><StatusPill status={transfer.status} /></td>
                <td className="row-link-cell"><Link className="row-link" href={`/transfer/${transfer.id}`} aria-label={`Buka ${transfer.reference}`}><Icon name="chevronRight" size={17} /></Link></td>
              </tr>)}
            </tbody>
          </table>
        </div> : <EmptyState icon="transfer" title={transfers.length ? "Tidak ada hasil" : "Belum ada transfer"}
          description={transfers.length ? "Coba kata kunci atau status yang lain." : "Pengajuan transfer akan muncul di sini."} />}
        <div className="table-footer">{results.length === transfers.length ? `${formatNumber(transfers.length)} transfer` : `${formatNumber(results.length)} dari ${formatNumber(transfers.length)} transfer`}</div>
      </section>}
    </>
  );
}

interface DraftItem {
  row: number;
  product_id: number;
  quantity: string;
}

type TransferCallbacks = { token: string; user: User; onExpired: () => void; onChange: () => void };

export function NewTransfer({ data, token, user, onExpired, onChange }: TransferCallbacks & { data: StockResource }) {
  const router = useRouter();
  const nextRow = useRef(1);
  const [items, setItems] = useState<DraftItem[]>([{ row: 0, product_id: 0, quantity: "1" }]);
  const [note, setNote] = useState("");
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState("");
  const products = data.data?.stock.filter((row) => row.location_id === user.location_id) ?? [];

  function editItem(id: number, update: Partial<Omit<DraftItem, "row">>) {
    setItems((current) => current.map((item) => item.row === id ? { ...item, ...update } : item));
  }

  async function submit(event: FormEvent<HTMLFormElement>) {
    event.preventDefault();
    setBusy(true);
    setError("");
    try {
      const { transfer } = await api<{ transfer: Transfer }>("transfers", token, {
        method: "POST",
        body: JSON.stringify({
          note: note.trim(),
          items: items.map(({ product_id, quantity }) => ({ product_id, quantity: Number(quantity) })),
        }),
      });
      onChange();
      router.push(`/transfer/${transfer.id}`);
    } catch (reason) {
      if (reason instanceof ApiError && reason.status === 401) onExpired();
      setError((reason as Error).message);
    } finally {
      setBusy(false);
    }
  }

  if (user.role !== "branch_staff") {
    return <><BackToTransfers /><section className="panel"><EmptyState icon="lock" title="Pengajuan dibuat oleh Staf Cabang"
      description="Buka daftar transfer untuk menangani pengajuan yang masuk." /></section></>;
  }

  return (
    <>
      <BackToTransfers />
      <SectionHeading title="Ajukan transfer" description="Pilih barang dan jumlah yang dibutuhkan cabang Anda." />
      {data.error && <AlertState message={data.error} retry={data.refresh} />}
      {!data.data && data.loading && <TableLoading />}
      {data.data && <form className="panel transfer-form" onSubmit={submit}>
        <div className="panel-header"><div><h2>Rute transfer</h2><p>Gudang akan meninjau pengajuan sebelum pengiriman.</p></div></div>
        <div className="route-summary">
          <div><span className="product-icon"><Icon name="warehouse" /></span><span><small>Asal</small><strong>Gudang Pusat</strong></span></div>
          <Icon name="arrowRight" className="route-arrow" />
          <div><span className="product-icon"><Icon name="pin" /></span><span><small>Tujuan</small><strong>{user.location_name}</strong></span></div>
        </div>
        <div className="form-content">
          <h2>Barang yang diajukan</h2>
          {error && <FormError>{error}</FormError>}
          {!products.length && <p className="text-muted">Katalog produk masih kosong.</p>}
          {items.map((item, index) => (
            <div className="draft-item" key={item.row}>
              <label className="field">Produk {index + 1}
                <select value={item.product_id || ""} required disabled={busy} onChange={(event) => editItem(item.row, { product_id: Number(event.target.value) })}>
                  <option value="">Pilih produk</option>
                  {products.map((product) => <option key={product.product_id} value={product.product_id}
                    disabled={items.some((other) => other.row !== item.row && other.product_id === product.product_id)}>
                    {product.product_name} · {product.sku}
                  </option>)}
                </select>
              </label>
              <label className="field">Jumlah
                <input type="number" min="1" max="1000000" step="1" inputMode="numeric" required
                  value={item.quantity} disabled={busy} onChange={(event) => editItem(item.row, { quantity: event.target.value })} />
              </label>
              <button type="button" className="icon-button remove-item" aria-label={`Hapus produk ${index + 1}`}
                disabled={items.length === 1 || busy} onClick={() => setItems((current) => current.filter((row) => row.row !== item.row))}>
                <Icon name="close" size={17} />
              </button>
            </div>
          ))}
          <button type="button" className="button button-secondary add-item" disabled={busy || items.length >= Math.min(100, products.length)}
            onClick={() => {
              const row = nextRow.current++;
              setItems((current) => [...current, { row, product_id: 0, quantity: "1" }]);
            }}>
            <Icon name="plus" size={16} />Tambah produk
          </button>
          <label className="field note-field">Catatan <span>(opsional)</span>
            <textarea placeholder="Persediaan untuk pembukaan cabang baru" value={note} maxLength={500}
              onChange={(event) => setNote(event.target.value)} rows={3} disabled={busy} />
          </label>
        </div>
        <div className="form-footer">
          <Link className="button button-secondary" href="/transfer">Batal</Link>
          <button className="button button-primary" type="submit" disabled={busy || !products.length}>
            {busy ? "Mengirim pengajuan…" : "Kirim pengajuan"}<Icon name="arrowRight" size={17} />
          </button>
        </div>
      </form>}
    </>
  );
}

function availableActions(transfer: Transfer, user: User): Action[] {
  if (user.role === "warehouse_admin") {
    if (transfer.status === "requested") return ["approve", "cancel"];
    if (transfer.status === "approved") return ["ship", "cancel"];
    return [];
  }
  if (transfer.destination_id !== user.location_id) return [];
  if (transfer.status === "shipped") return ["receive"];
  if (transfer.status === "requested") return ["cancel"];
  return [];
}

function ConfirmAction({ action, onClose, onConfirm, busy, error }: {
  action: Action;
  onClose: () => void;
  onConfirm: () => void;
  busy: boolean;
  error: string;
}) {
  const dialog = useRef<HTMLDialogElement>(null);
  useEffect(() => {
    const element = dialog.current;
    element?.showModal();
    return () => element?.close();
  }, []);

  return (
    <dialog ref={dialog} className="confirmation" aria-labelledby="confirm-title" aria-describedby="confirm-description"
      onCancel={(event) => { event.preventDefault(); if (!busy) onClose(); }}>
      <div className="confirmation-body">
        <div className="confirm-heading"><h2 id="confirm-title">{ACTION_LABEL[action]}?</h2>
          <button className="icon-button" type="button" aria-label="Tutup" disabled={busy} onClick={onClose}><Icon name="close" size={17} /></button>
        </div>
        <p id="confirm-description">{ACTION_DESCRIPTION[action]}</p>
        {error && <FormError>{error}</FormError>}
      </div>
      <div className="form-footer">
        <button className="button button-secondary" type="button" disabled={busy} onClick={onClose}>Kembali</button>
        <button className={`button ${action === "cancel" ? "button-danger" : "button-primary"}`} type="button" disabled={busy} onClick={onConfirm}>
          {busy ? "Memproses…" : ACTION_LABEL[action]}
        </button>
      </div>
    </dialog>
  );
}

export function TransferPage({ id, token, user, onExpired, onChange }: TransferCallbacks & { id: number }) {
  const resource = useResource<TransferDetail>(`transfers/${id}`, token, onExpired);
  const [action, setAction] = useState<Action | null>(null);
  const [busy, setBusy] = useState(false);
  const [actionError, setActionError] = useState("");
  const [notice, setNotice] = useState("");
  const detail = resource.data;
  const transfer = detail?.transfer;
  const actions = transfer ? availableActions(transfer, user) : [];

  async function execute() {
    if (!action) return;
    setBusy(true);
    setActionError("");
    try {
      const next = await api<TransferDetail>(`transfers/${id}/${action}`, token, { method: "POST" });
      resource.setData(next);
      setNotice(`Status transfer diperbarui menjadi ${STATUS_LABEL[next.transfer.status].toLowerCase()}.`);
      setAction(null);
      onChange();
    } catch (reason) {
      if (reason instanceof ApiError && reason.status === 401) onExpired();
      setActionError((reason as Error).message);
    } finally {
      setBusy(false);
    }
  }

  return (
    <>
      <BackToTransfers />
      {resource.error && <AlertState message={resource.error} retry={resource.refresh} />}
      {!detail && resource.loading && <TableLoading />}
      {transfer && detail && <>
        <div className="section-heading detail-heading">
          <div><div className="reference-heading"><h1>{transfer.reference}</h1><StatusPill status={transfer.status} /></div>
            <p>Diajukan oleh {transfer.requested_by_name} · {formatDateTime(transfer.created_at)}</p></div>
          <div className="detail-actions">
            <button className="button button-secondary refresh-icon" type="button" aria-label="Muat ulang transfer" title="Muat ulang transfer"
              disabled={resource.loading} onClick={() => { setNotice(""); resource.refresh(); }}>
              <Icon name="refresh" size={16} />
            </button>
            {actions.slice().reverse().map((option) => (
              <button className={`button ${option === "cancel" ? "button-secondary text-danger" : "button-primary"}`} type="button" key={option}
                disabled={resource.loading}
                onClick={() => { setActionError(""); setAction(option); }}>
                {option !== "cancel" && <Icon name={option === "ship" ? "transfer" : "check"} size={17} />}
                {ACTION_LABEL[option]}
              </button>
            ))}
          </div>
        </div>
        {notice && <div className="form-success" role="status"><Icon name="checkCircle" size={18} />{notice}</div>}
        <div className="detail-grid">
          <section className="panel detail-products">
            <div className="panel-header"><div><h2>Detail transfer</h2><p>{formatNumber(transfer.items.length)} produk</p></div></div>
            <div className="route-summary">
              <div><span className="product-icon"><Icon name="warehouse" /></span><span><small>Asal</small><strong>{transfer.source_name}</strong></span></div>
              <Icon name="arrowRight" className="route-arrow" />
              <div><span className="product-icon"><Icon name="pin" /></span><span><small>Tujuan</small><strong>{transfer.destination_name}</strong></span></div>
            </div>
            <div className="table-scroll">
              <table className="data-table compact-table">
                <thead><tr><th scope="col">Produk</th><th scope="col" className="numeric">Jumlah</th></tr></thead>
                <tbody>{transfer.items.map((item) => <tr key={item.product_id}>
                  <th scope="row">{item.product_name}<small className="table-subtitle sku">{item.sku}</small></th>
                  <td className="numeric">{formatNumber(item.quantity)} <span className="text-muted">{item.unit}</span></td>
                </tr>)}</tbody>
              </table>
            </div>
            {transfer.note && <div className="transfer-note"><h3>Catatan pengajuan</h3><p>{transfer.note}</p></div>}
          </section>
          <section className="panel history-panel">
            <div className="panel-header"><div><h2>Riwayat status</h2></div><Icon name="clock" size={18} /></div>
            <ol className="timeline">{detail.history.map((entry, index) => (
              <li key={`${entry.status}-${entry.created_at}`}>
                <span className={`timeline-marker status-${entry.status}`}><Icon name={index === 0 && entry.status === "requested" ? "clipboard" : entry.status === "cancelled" ? "close" : "check"} size={13} /></span>
                <div><strong>{STATUS_LABEL[entry.status]}</strong><p>{entry.user_name}</p><time dateTime={entry.created_at}>{formatDateTime(entry.created_at)}</time></div>
              </li>
            ))}</ol>
          </section>
        </div>
        <section className="panel mutations">
          <div className="panel-header"><div><h2>Mutasi stok</h2><p>Perubahan persediaan untuk transfer ini.</p></div></div>
          {detail.mutations.length ? <div className="table-scroll">
            <table className="data-table mutation-table">
              <thead><tr><th scope="col">Waktu</th><th scope="col">Mutasi</th><th scope="col">Lokasi</th><th scope="col">Produk</th><th scope="col" className="numeric">Jumlah</th><th scope="col" className="numeric">Fisik</th><th scope="col" className="numeric">Cadangan</th><th scope="col">Pengguna</th></tr></thead>
              <tbody>{detail.mutations.map((entry) => <tr key={entry.id}>
                <td className="text-muted">{formatDateTime(entry.created_at)}</td>
                <th scope="row">{MUTATION_LABEL[entry.kind]}</th><td>{entry.location_name}</td>
                <td>{entry.product_name}<span className="table-subtitle sku">{entry.sku}</span></td>
                <td className="numeric">{formatNumber(entry.quantity)}</td>
                <td className="numeric">{formatDelta(entry.physical_delta)}</td>
                <td className="numeric">{formatDelta(entry.reserved_delta)}</td>
                <td className="text-muted">{entry.user_name}</td>
              </tr>)}</tbody>
            </table>
          </div> : <EmptyState icon="box" title="Belum ada mutasi stok" />}
        </section>
      </>}
      {action && <ConfirmAction action={action} busy={busy} error={actionError} onConfirm={execute} onClose={() => setAction(null)} />}
    </>
  );
}
