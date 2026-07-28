import { type FormEvent, useState } from 'react';

interface Props {
  onLogin: (username: string, password: string) => Promise<void>;
}

export function LoginPage({ onLogin }: Props) {
  const [username, setUsername] = useState('wscz');
  const [password, setPassword] = useState('');
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState('');

  async function submit(event: FormEvent<HTMLFormElement>) {
    event.preventDefault();
    setBusy(true);
    setError('');
    try {
      await onLogin(username, password);
    } catch (caught) {
      setError(caught instanceof Error ? caught.message : String(caught));
    } finally {
      setBusy(false);
    }
  }

  return (
    <main className="auth-shell">
      <section className="login-card" aria-labelledby="login-title">
        <div className="brand-mark large"><span>鲸</span></div>
        <div className="login-heading">
          <p className="eyebrow">TG / V4 PRESET MIDDLEWARE</p>
          <h1 id="login-title">登录控制台</h1>
          <p>验证管理账号后进入预设与上游配置。</p>
        </div>
        <form className="login-form" onSubmit={submit}>
          <label>
            <span>账号</span>
            <input value={username} onChange={(event) => setUsername(event.target.value)} autoComplete="username" autoFocus required />
          </label>
          <label>
            <span>密码</span>
            <input type="password" value={password} onChange={(event) => setPassword(event.target.value)} autoComplete="current-password" required />
          </label>
          {error && <p className="login-error" role="alert">{error}</p>}
          <button className="primary-button login-submit" type="submit" disabled={busy}>
            {busy ? '正在登录…' : '进入控制台'}
          </button>
        </form>
      </section>
    </main>
  );
}

export function SessionLoading() {
  return (
    <main className="auth-shell">
      <div className="session-loading" role="status">
        <div className="brand-mark large"><span>鲸</span></div>
        <p>正在验证控制台会话…</p>
      </div>
    </main>
  );
}
