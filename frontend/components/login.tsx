import { useState, type FormEvent } from "react";
import { DEMO_ACCOUNTS, DEMO_PASSWORD, api, type User } from "@/lib/inventory";
import { Icon } from "./icon";

export function Brand() {
  return (
    <div className="brand">
      <span className="brand-mark"><Icon name="layers" size={23} /></span>
      <span>Lintas Stok</span>
    </div>
  );
}

export function FormError({ children }: { children: string }) {
  return <div className="form-error" role="alert"><Icon name="alert" size={17} />{children}</div>;
}

export function Login({ onLogin, sessionError }: {
  onLogin: (token: string, user: User) => void;
  sessionError?: string;
}) {
  const [email, setEmail] = useState("");
  const [password, setPassword] = useState("");
  const [showPassword, setShowPassword] = useState(false);
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState(sessionError ?? "");

  async function submit(event: FormEvent<HTMLFormElement>) {
    event.preventDefault();
    setBusy(true);
    setError("");
    try {
      const session = await api<{ token: string; user: User }>("auth/login", undefined, {
        method: "POST",
        body: JSON.stringify({ email: email.trim(), password }),
      });
      onLogin(session.token, session.user);
    } catch (reason) {
      setError((reason as Error).message);
    } finally {
      setBusy(false);
    }
  }

  return (
    <main className="login-page">
      <section className="login-content">
        <Brand />
        <div className="login-body">
          <h1>Masuk ke inventaris</h1>
          <p>Kelola stok dan perpindahan barang antar lokasi.</p>
          <form className="login-form" onSubmit={submit}>
            {error && <FormError>{error}</FormError>}
            <label className="field">Email
              <input name="email" type="email" autoComplete="username" placeholder="nama@perusahaan.com"
                value={email} onChange={(event) => setEmail(event.target.value)} required disabled={busy} />
            </label>
            <label className="field">Kata sandi
              <span className="password-input">
                <input name="password" type={showPassword ? "text" : "password"} autoComplete="current-password"
                  value={password} onChange={(event) => setPassword(event.target.value)}
                  placeholder="Masukkan kata sandi" required disabled={busy} />
                <button type="button" className="icon-button password-toggle"
                  aria-label={showPassword ? "Sembunyikan kata sandi" : "Tampilkan kata sandi"}
                  onClick={() => setShowPassword(!showPassword)}>
                  <Icon name={showPassword ? "eyeOff" : "eye"} size={17} />
                </button>
              </span>
            </label>
            <button className="button button-primary login-submit" type="submit" disabled={busy}>
              {busy ? "Memeriksa akun…" : "Masuk"}<Icon name="arrowRight" size={17} />
            </button>
          </form>
          <div className="demo-accounts">
            <h2>Akun demo</h2>
            {DEMO_ACCOUNTS.map((account) => (
              <button key={account.email} type="button" disabled={busy}
                className={email === account.email ? "demo-account selected" : "demo-account"}
                onClick={() => { setEmail(account.email); setPassword(DEMO_PASSWORD); setError(""); }}>
                <span className="demo-icon"><Icon name={account.icon} size={17} /></span>
                <span><strong>{account.name}</strong><small>{account.location}</small></span>
                <Icon name={email === account.email ? "check" : "arrowUpRight"} size={15} />
              </button>
            ))}
          </div>
        </div>
        <p className="login-footer">Demo inventaris multi-cabang</p>
      </section>
      <aside className="login-visual" aria-label="Jaringan lokasi inventaris">
        <div className="network-caption"><span className="network-indicator" /> Distribusi antar lokasi</div>
        <figure className="network-map">
          <div className="network-center">
            <div className="network-symbol"><Icon name="warehouse" size={32} /></div>
            <div><strong>Gudang Pusat</strong><small>Asal transfer</small></div>
          </div>
          <div className="network-path" aria-hidden="true"><span /><span /></div>
          <div className="network-branches">
            <div className="network-branch"><Icon name="pin" size={20} /><span>Jakarta</span></div>
            <div className="network-branch"><Icon name="pin" size={20} /><span>Bandung</span></div>
          </div>
        </figure>
        <div className="network-legend">
          <div><Icon name="clipboard" size={19} /><span>Pengajuan</span></div>
          <div><Icon name="transfer" size={19} /><span>Pengiriman</span></div>
          <div><Icon name="checkCircle" size={19} /><span>Penerimaan</span></div>
        </div>
      </aside>
    </main>
  );
}
