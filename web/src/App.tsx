import { lazy, Suspense, useEffect } from 'react';
import { BrowserRouter, Link, Navigate, Route, Routes, useLocation } from 'react-router-dom';
import { PanelProvider, usePanel } from '@/context/PanelContext';
import { AppShell } from '@/components/layout/AppShell';
import { OverviewPage } from '@/pages/OverviewPage';
import { LoginPage } from '@/pages/LoginPage';
import { attachFormAriaSync } from '@/lib/formValidation';
import { Brand } from '@/components/layout/Brand';
import { Button, Card } from '@/components/ui/primitives';

const NodesPage = lazy(() => import('@/pages/NodesPage').then((m) => ({ default: m.NodesPage })));
const SubscriptionsPage = lazy(() => import('@/pages/SubscriptionsPage').then((m) => ({ default: m.SubscriptionsPage })));
const OutboundsPage = lazy(() => import('@/pages/OutboundsPage').then((m) => ({ default: m.OutboundsPage })));
const RoutingPage = lazy(() => import('@/pages/RoutingPage').then((m) => ({ default: m.RoutingPage })));
const SettingsPage = lazy(() => import('@/pages/SettingsPage').then((m) => ({ default: m.SettingsPage })));

const Skeleton = () => (
  <div className="space-y-3" aria-busy="true" aria-label="Loading">
    <div className="h-9 w-72 max-w-full rounded-lg bg-muted animate-pulse" />
    <div className="h-64 rounded-2xl border border-border bg-surface animate-pulse" />
  </div>
);

function NotFoundPage() {
  const { t } = usePanel();
  return (
    <Card className="mx-auto my-12 max-w-sm p-6 text-center space-y-3">
      <div className="heading-4 font-mono text-ink">404</div>
      <Link to="/" className="inline-flex items-center justify-center rounded-lg bg-brand px-4 py-2 button-sm text-on-brand hover:opacity-90">
        {t('nav.overview')}
      </Link>
    </Card>
  );
}

function PanelGate() {
  const location = useLocation();
  const { authChecking, authRequired, authenticated, backendConnected, settings, t } = usePanel();
  if (authChecking) return <div className="min-h-dvh bg-canvas flex items-center justify-center p-6"><Skeleton /></div>;
  if (!backendConnected) return (
    <main className="grid min-h-dvh place-items-center bg-canvas px-5">
      <div role="alert" className="max-w-sm space-y-4 text-center">
        <Brand />
        <h1 className="heading-6 text-ink">{t('ux.offline')}</h1>
        <Button variant="primary" onClick={() => window.location.reload()}>{t('ux.retry')}</Button>
      </div>
    </main>
  );
  if (!authenticated && !authRequired) return <LoginPage />;
  if (authRequired && !authenticated) {
    if (settings.webPath && location.pathname !== settings.webPath) return <Navigate to={settings.webPath} replace />;
    return <LoginPage />;
  }
  return (
    <AppShell>
      <Suspense fallback={<Skeleton />}>
        <Routes>
          <Route path="/" element={<OverviewPage />} />
          {settings.webPath && settings.webPath !== '/' && (
            <>
              <Route path={settings.webPath} element={<Navigate to="/" replace />} />
              <Route path={`${settings.webPath}/*`} element={<Navigate to="/" replace />} />
            </>
          )}
          <Route path="/nodes" element={<NodesPage />} />
          <Route path="/subscriptions" element={<SubscriptionsPage />} />
          <Route path="/outbounds" element={<OutboundsPage />} />
          <Route path="/routing" element={<RoutingPage />} />
          <Route path="/settings" element={<SettingsPage />} />
          <Route path="/inbounds" element={<Navigate to="/nodes" replace />} />
          <Route path="/free-outbounds" element={<Navigate to="/outbounds" replace />} />
          <Route path="/marketplace" element={<Navigate to="/outbounds" replace />} />
          <Route path="*" element={<NotFoundPage />} />
        </Routes>
      </Suspense>
    </AppShell>
  );
}

export function App() {
  useEffect(() => attachFormAriaSync(document), []);
  return (
    <BrowserRouter>
      <PanelProvider>
        <PanelGate />
      </PanelProvider>
    </BrowserRouter>
  );
}

export default App;
