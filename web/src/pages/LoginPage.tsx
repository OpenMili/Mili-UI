import { useState } from 'react';
import { ArrowRight, Eye, EyeSlash, Moon, Sun, WarningCircle } from '@phosphor-icons/react';
import { Brand } from '@/components/layout/Brand';
import { Orbit } from '@/components/charts/OverviewStats';
import { Button, Field } from '@/components/ui/primitives';
import { usePanel } from '@/context/PanelContext';
import { LanguageSelect } from '@/components/ui/Select';

export function LoginPage() {
  const { t, resolvedTheme, toggleThemeQuick, twoFactorRequired, loginWithPassword, authRequired, resumePreview } = usePanel();
  const [username, setUsername] = useState('');
  const [password, setPassword] = useState('');
  const [showPass, setShowPass] = useState(false);
  const [totp, setTotp] = useState('');
  const [busy, setBusy] = useState(false);
  const [err, setErr] = useState('');

  const handleSubmit = async (e: React.FormEvent<HTMLFormElement>) => {
    e.preventDefault();
    if (busy || !username.trim() || !password || (twoFactorRequired && totp.length !== 6)) return;
    setErr('');
    setBusy(true);
    try {
      await loginWithPassword(username.trim(), password, totp.trim() || undefined);
    } catch (e) {
      setErr(e instanceof Error ? e.message : 'Authentication failed');
    } finally {
      setBusy(false);
    }
  };

  return (
    <div className="om-login">
      <header className="om-login-tools">
        <LanguageSelect />
        <button type="button" onClick={toggleThemeQuick} aria-label={resolvedTheme === 'dark' ? t('header.switchToLight') : t('header.switchToDark')} className="om-tool">
          {resolvedTheme === 'dark' ? <Sun size={19} /> : <Moon size={19} />}
        </button>
      </header>
      <main className="om-login-main">
        <div className="om-login-visual"><Brand expanded /><Orbit className="om-login-orbit" /></div>
        <section className="om-login-form">
          <Brand expanded />
          <h1>{t(authRequired ? 'login.title' : 'login.previewClosed')}</h1>
          {!authRequired ? <div className="space-y-5">
            <p className="text-sm text-ink-secondary">{t('login.previewHint')}</p>
            {err && <p role="alert" className="text-sm text-danger">{err}</p>}
            <Button id="resume-preview" variant="primary" className="w-full" disabled={busy} onClick={async () => {
              setBusy(true);
              try { await resumePreview(); } catch { setErr(t('ux.offline')); } finally { setBusy(false); }
            }}>{t('login.resumePreview')}<ArrowRight size={18} /></Button>
          </div> : <form onSubmit={handleSubmit} onChange={() => setErr('')} className="space-y-5">
            <Field id="login-user" label={t('login.username')}>
              <input id="login-user" name="username" type="text" required autoFocus autoComplete="username" autoCapitalize="none" spellCheck={false} placeholder={t('login.usernameHint')} value={username} onChange={(e) => setUsername(e.target.value)} className="om-input text-sm" />
            </Field>
            <Field id="login-pass" label={t('login.password')}>
              <div className="relative">
                <input id="login-pass" name="password" type={showPass ? 'text' : 'password'} required autoComplete="current-password" value={password} onChange={(e) => setPassword(e.target.value)} className="om-input pr-10 font-mono text-sm" />
                <button type="button" onClick={() => setShowPass((v) => !v)} aria-label={showPass ? t('login.hidePass') : t('login.showPass')} title={showPass ? t('login.hidePass') : t('login.showPass')} className="absolute right-2 top-1/2 -translate-y-1/2 rounded p-1 text-ink-muted hover:text-ink">
                  {showPass ? <EyeSlash size={16} aria-hidden="true" /> : <Eye size={16} aria-hidden="true" />}
                </button>
              </div>
            </Field>
            {twoFactorRequired && (
              <Field id="login-totp" label={t('login.totp')}>
                <input id="login-totp" type="text" autoComplete="one-time-code" required minLength={6} maxLength={6} inputMode="numeric" placeholder={t('login.totpPh')} value={totp} onChange={(e) => setTotp(e.target.value.replace(/[^0-9]/g, ''))} className="om-input font-mono tabular-nums text-sm" />
              </Field>
            )}
            {err && (
              <div role="alert" className="flex items-center gap-1.5 rounded-lg border border-danger/30 bg-danger/10 px-3 py-2 caption-4 text-danger">
                <WarningCircle size={14} className="shrink-0" aria-hidden="true" />
                <span>{err}</span>
              </div>
            )}
            <Button variant="primary" size="md" type="submit" disabled={busy || !username.trim() || !password || (twoFactorRequired && totp.length !== 6)} className="w-full">
              {busy ? t('login.signingIn') : t('login.submit')} <ArrowRight size={18} />
            </Button>
          </form>}
        </section>
      </main>
    </div>
  );
}
