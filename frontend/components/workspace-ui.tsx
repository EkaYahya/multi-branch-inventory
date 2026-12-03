import type { ReactNode } from "react";
import { STATUS_LABEL, type Status } from "@/lib/inventory";
import { Icon, type IconName } from "./icon";

export function StatusPill({ status }: { status: Status }) {
  return <span className={`status-pill status-${status}`}><span aria-hidden="true" />{STATUS_LABEL[status]}</span>;
}

export function SectionHeading({ title, description, action }: {
  title: string;
  description: string;
  action?: ReactNode;
}) {
  return (
    <div className="section-heading">
      <div><h1>{title}</h1><p>{description}</p></div>
      {action}
    </div>
  );
}

export function Search({ value, onChange, placeholder }: {
  value: string;
  onChange: (value: string) => void;
  placeholder: string;
}) {
  return (
    <label className="search-field">
      <Icon name="search" size={17} />
      <input aria-label={placeholder} type="search" placeholder={placeholder} value={value}
        onChange={(event) => onChange(event.target.value)} />
    </label>
  );
}

export function EmptyState({ icon, title, description, action }: {
  icon: IconName;
  title: string;
  description?: string;
  action?: ReactNode;
}) {
  return (
    <div className="empty-state">
      <span className="empty-icon"><Icon name={icon} size={22} /></span>
      <strong>{title}</strong>
      {description && <p>{description}</p>}
      {action}
    </div>
  );
}

export function AlertState({ message, retry }: { message: string; retry: () => void }) {
  return (
    <div className="panel">
      <EmptyState icon="alert" title="Data gagal dimuat" description={message}
        action={<button className="button button-secondary" onClick={retry}><Icon name="refresh" size={16} />Coba lagi</button>} />
    </div>
  );
}

export function TableLoading() {
  return <div className="panel" role="status"><EmptyState icon="clock" title="Memuat data…" /></div>;
}
