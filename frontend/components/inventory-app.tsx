"use client";

import Link from "next/link";
import { usePathname, useRouter } from "next/navigation";
import { useCallback, useEffect, useRef, useState, type ReactNode } from "react";
import { api, type Location, type Stock, type Transfer, type User } from "@/lib/inventory";
import { useResource } from "@/lib/use-resource";
import { Icon } from "./icon";
import { Brand, Login } from "./login";
import { StockPage } from "./stock";
import { TransferList, NewTransfer, TransferPage } from "./transfers";

const sessionKey = "lintas-stok-session";

export function InventoryApp({ children }: { children: ReactNode }) {
  const [session, setSession] = useState<{ user: User; token: string } | null>(null);
  const [checking, setChecking] = useState(true);
  const [sessionError, setSessionError] = useState("");
  const router = useRouter();

  useEffect(() => {
    const controller = new AbortController();
    const token = window.sessionStorage.getItem(sessionKey);
    if (!token) {
      setChecking(false);
      return;
    }
    api<{ user: User }>("auth/me", token, { signal: controller.signal })
      .then(({ user }) => setSession({ user, token }))
      .catch((reason: Error) => {
        if (controller.signal.aborted) return;
        window.sessionStorage.removeItem(sessionKey);
        setSessionError(reason.message);
      })
      .finally(() => {
        if (!controller.signal.aborted) setChecking(false);
      });
    return () => controller.abort();
  }, []);

  const logout = useCallback((expired = false) => {
    window.sessionStorage.removeItem(sessionKey);
    setSession(null);
    setSessionError(expired ? "Sesi Anda berakhir. Silakan masuk kembali." : "");
    if (!expired) router.replace("/");
  }, [router]);

  function login(token: string, user: User) {
    window.sessionStorage.setItem(sessionKey, token);
    setSessionError("");
    setSession({ token, user });
  }

  if (checking) return <div className="session-loading" role="status"><Brand /><span>Memeriksa sesi…</span></div>;
  if (!session) return <Login onLogin={login} sessionError={sessionError} />;

  return <Workspace {...session} logout={logout}>{children}</Workspace>;
}

function Workspace({ user, token, logout, children }: {
  user: User;
  token: string;
  logout: (expired?: boolean) => void;
  children: ReactNode;
}) {
  const pathname = usePathname();
  const router = useRouter();
  const onExpired = useCallback(() => logout(true), [logout]);
  const stock = useResource<{ locations: Location[]; stock: Stock[] }>("stock", token, onExpired);
  const transfers = useResource<{ transfers: Transfer[] }>("transfers", token, onExpired);
  const [locationId, setLocationId] = useState(user.location_id ?? 1);
  const warehouse = user.role === "warehouse_admin";
  const isTransfer = pathname.startsWith("/transfer");
  const isNew = pathname === "/transfer/baru";
  const transferId = Number(pathname.match(/^\/transfer\/(\d+)$/)?.[1]) || null;
  const list = pathname === "/transfer" ? "transfers" : isTransfer ? null : "stock";
  const previousList = useRef(list);
  const { refresh: refreshStock } = stock;
  const { refresh: refreshTransfers } = transfers;
  const activeLocation = stock.data?.locations.find((location) => location.id === locationId);
  const role = warehouse ? "Admin Gudang" : "Staf Cabang";
  const initials = user.name.trim().split(/\s+/).slice(0, 2).map((word) => word[0]).join("").toUpperCase();
  const pending = (transfers.data?.transfers ?? []).filter((transfer) => transfer.status === "requested").length;

  useEffect(() => {
    if (previousList.current === list) return;
    previousList.current = list;
    if (list === "stock") refreshStock();
    if (list === "transfers") refreshTransfers();
  }, [list, refreshStock, refreshTransfers]);

  function refreshData() {
    refreshStock();
    refreshTransfers();
  }

  return (
    <div className="workspace">
      <a className="skip-link" href="#konten">Langsung ke konten</a>
      <aside className="sidebar">
        <Link href="/" aria-label="Lintas Stok, halaman utama" className="sidebar-brand"><Brand /></Link>
        <div className="sidebar-content">
          <nav className="sidebar-nav" aria-label="Menu utama">
            <p className="nav-label">Inventaris</p>
            <Link href="/stok" className={!isTransfer ? "nav-link current" : "nav-link"} aria-current={!isTransfer ? "page" : undefined}>
              <Icon name="box" size={18} /><span>Stok per lokasi</span>
            </Link>
            <Link href="/transfer" className={isTransfer ? "nav-link current" : "nav-link"} aria-current={pathname === "/transfer" ? "page" : undefined}>
              <Icon name="transfer" size={18} /><span>Transfer stok</span>
              {warehouse && pending > 0 && <span className="nav-count" aria-label={`${pending} pengajuan menunggu`}>{pending}</span>}
            </Link>
          </nav>
          <nav className="location-nav" aria-label="Lokasi">
            <p className="nav-label">Lokasi</p>
            {stock.data?.locations.map((location) => (
              <button type="button" key={location.id}
                className={`nav-location ${!isTransfer && activeLocation?.id === location.id ? "active-location" : ""}`}
                onClick={() => { setLocationId(location.id); router.push("/stok"); }}>
                <Icon name={location.kind === "warehouse" ? "warehouse" : "pin"} size={16} />
                <span>{location.name}</span>
              </button>
            ))}
          </nav>
        </div>
        <div className="profile">
          <span className="avatar" aria-hidden="true">{initials}</span>
          <span className="profile-text"><strong>{user.name}</strong><small>{role}</small></span>
          <button className="icon-button sign-out" type="button" aria-label="Keluar" title="Keluar" onClick={() => logout()}>
            <Icon name="logout" size={17} />
          </button>
        </div>
      </aside>
      <div className="workspace-main">
        <header className="topbar">
          <nav className="breadcrumb" aria-label="Lokasi halaman">
            <span>Inventaris</span><Icon name="chevronRight" size={13} />
            {isTransfer ? <Link href="/transfer">Transfer stok</Link> : <strong>Stok per lokasi</strong>}
            {(isNew || transferId) && <><Icon name="chevronRight" size={13} /><strong>{isNew ? "Pengajuan baru" : "Detail"}</strong></>}
          </nav>
          <span className="topbar-context"><Icon name={warehouse ? "warehouse" : "pin"} size={16} />{user.location_name || "Gudang Pusat"}</span>
        </header>
        <main id="konten" className="workspace-content">
          {children}
          {!isTransfer && <StockPage data={stock} locationId={locationId} changeLocation={setLocationId} />}
          {isTransfer && !isNew && !transferId && <TransferList data={transfers} warehouse={warehouse} />}
          {isNew && <NewTransfer data={stock} user={user} token={token} onExpired={onExpired} onChange={refreshData} />}
          {transferId !== null && <TransferPage key={transferId} id={transferId} token={token} user={user} onExpired={onExpired} onChange={refreshData} />}
        </main>
      </div>
    </div>
  );
}
