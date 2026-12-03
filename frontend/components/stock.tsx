import { useState } from "react";
import { formatNumber, type Location, type Stock } from "@/lib/inventory";
import type { Resource } from "@/lib/use-resource";
import { Icon, type IconName } from "./icon";
import { AlertState, EmptyState, Search, SectionHeading, TableLoading } from "./workspace-ui";

export type StockResource = Resource<{ locations: Location[]; stock: Stock[] }>;

const metrics = [
  { key: "physical", label: "Stok fisik", icon: "box", description: "Produk dengan barang di lokasi" },
  { key: "reserved", label: "Dicadangkan", icon: "lock", description: "Produk dengan cadangan aktif" },
  { key: "available", label: "Stok tersedia", icon: "checkCircle", description: "Produk yang bisa dialokasikan" },
] as const satisfies readonly { key: "physical" | "reserved" | "available"; label: string; icon: IconName; description: string }[];

export function StockPage({ data, locationId, changeLocation }: {
  data: StockResource;
  locationId: number;
  changeLocation: (id: number) => void;
}) {
  const [query, setQuery] = useState("");
  const locations = data.data?.locations ?? [];
  const location = locations.find((item) => item.id === locationId) ?? locations[0];
  const rows = (data.data?.stock ?? []).filter((row) => row.location_id === location?.id);
  const needle = query.trim().toLowerCase();
  const results = rows.filter((row) => `${row.product_name} ${row.sku}`.toLowerCase().includes(needle));

  return (
    <>
      <SectionHeading title="Stok per lokasi" description="Pantau persediaan fisik, cadangan, dan stok tersedia."
        action={<button className="button button-secondary" onClick={data.refresh} disabled={data.loading}>
          <Icon name="refresh" size={16} />Muat ulang
        </button>} />
      {data.error && <AlertState message={data.error} retry={data.refresh} />}
      {!data.data && data.loading && <TableLoading />}
      {data.data && <>
        <div className="metrics-grid grid grid-cols-1 gap-4 sm:grid-cols-3">
          {metrics.map((metric) => (
            <div className={`metric-card metric-${metric.key}`} key={metric.key}>
              <div className="metric-label">{metric.label}<span><Icon name={metric.icon} size={19} /></span></div>
              <div className="metric-value">{formatNumber(rows.filter((row) => row[metric.key] > 0).length)}<small> SKU</small></div>
              <p>{metric.description}</p>
            </div>
          ))}
        </div>
        <section className="panel">
          <div className="panel-header stock-header">
            <div><h2>Persediaan</h2><p>{location?.name ?? "Lokasi"}</p></div>
            <div className="table-filters">
              <Search value={query} onChange={setQuery} placeholder="Cari produk atau SKU" />
              {locations.length > 1 && <label className="select-field location-select">
                <Icon name="pin" size={16} />
                <select value={location?.id} aria-label="Pilih lokasi"
                  onChange={(event) => changeLocation(Number(event.target.value))}>
                  {locations.map((option) => <option value={option.id} key={option.id}>{option.name}</option>)}
                </select>
                <Icon name="chevronDown" size={14} />
              </label>}
            </div>
          </div>
          {results.length ? <div className="table-scroll stock-table-scroll">
            <table className="data-table stock-table">
              <thead><tr><th scope="col">Produk</th><th scope="col" className="stock-desktop-col">SKU</th><th scope="col" className="stock-desktop-col">Satuan</th><th scope="col" className="numeric">Fisik</th><th scope="col" className="numeric">Cadangan</th><th scope="col" className="numeric">Tersedia</th></tr></thead>
              <tbody>
                {results.map((row) => <tr key={row.product_id}>
                  <th scope="row"><span className="product-entry">
                    <span className="product-icon"><Icon name="box" size={16} /></span>
                    <span><span>{row.product_name}</span><small className="sku stock-mobile-meta">{row.sku} · {row.unit}</small></span>
                  </span></th>
                  <td className="sku stock-desktop-col">{row.sku}</td><td className="text-muted stock-desktop-col">{row.unit}</td>
                  <td className="numeric">{formatNumber(row.physical)}</td>
                  <td className={`numeric ${row.reserved ? "reserved-number" : "text-muted"}`}>{formatNumber(row.reserved)}</td>
                  <td className={`numeric available-number ${row.available === 0 ? "text-muted" : ""}`}>{formatNumber(row.available)}</td>
                </tr>)}
              </tbody>
            </table>
          </div> : <EmptyState icon="search" title={needle ? "Produk tidak ditemukan" : "Belum ada produk"}
            description={needle ? "Coba nama produk atau SKU yang lain." : undefined} />}
          <div className="table-footer">{results.length === rows.length ? `${formatNumber(rows.length)} produk` : `${formatNumber(results.length)} dari ${formatNumber(rows.length)} produk`}</div>
        </section>
      </>}
    </>
  );
}
