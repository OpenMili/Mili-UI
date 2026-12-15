import React, { useEffect, useMemo, useRef, useState } from 'react';
import { NavLink, useLocation, useNavigate } from 'react-router-dom';
import {
  ArrowsClockwise, ArrowCircleDown, ArrowCircleUp, GearSix, GitBranch, SquaresFour,
  List, MagnifyingGlass, Moon, PlugsConnected, QrCode, Sun, X,
} from '@phosphor-icons/react';
import { ruleName } from '@/components/routing/labels';
import { LanguageSelect } from '@/components/ui/Select';
import { usePanel } from '@/context/PanelContext';
import { FULL_NAME } from '@/lib/brand';
import { SidebarCard } from './HostInfo';
import { UpdateDialog, useUpdateStatus } from './UpdateStatus';
import { Brand } from './Brand';
import { NativeModal, ToastStack } from '@/components/ui/primitives';
import { cn } from '@/lib/utils';

interface NavEntry {
  to: string;
  label: string;
  icon: React.ComponentType<{ size?: number; weight?: 'regular' | 'fill'; className?: string }>;
  badge?: string;
  startsGroup?: boolean;
}

interface PaletteEntry {
  id: string;
  label: string;
  meta: string;
  icon: React.ComponentType<{ size?: number; className?: string }>;
  run: () => void;
}

export function AppShell({ children }: { children: React.ReactNode }) {
  const {
    t, nodes, subscriptions, outbounds, rules,
    resolvedTheme, toggleThemeQuick, reloadCore,
    toasts, dismissToast,
  } = usePanel();

  const location = useLocation();
  const navigate = useNavigate();
  const [mobileMenuOpen, setMobileMenuOpen] = useState(false);
  const cmdInput = useRef<HTMLInputElement>(null);
  const [cmdOpen, setCmdOpen] = useState(false);
  const [cmdQuery, setCmdQuery] = useState('');
  const [cmdIndex, setCmdIndex] = useState(0);
  const [updatesOpen, setUpdatesOpen] = useState(false);
  const updates = useUpdateStatus(updatesOpen);
  const openUpdates = React.useCallback(() => { setMobileMenuOpen(false); setUpdatesOpen(true); }, []);

  const navItems: NavEntry[] = useMemo(() => [
    { to: '/', label: t('nav.overview'), icon: SquaresFour },
    { to: '/subscriptions', label: t('nav.subscriptions'), icon: QrCode, badge: String(subscriptions.filter((s) => s.enabled).length) },
    { to: '/nodes', label: t('nav.nodes'), icon: ArrowCircleDown, startsGroup: true, badge: String(nodes.filter((n) => n.enabled).length) },
    { to: '/outbounds', label: t('nav.outbounds'), icon: ArrowCircleUp, badge: String(outbounds.filter((o) => o.kind !== 'block').length) },
    { to: '/routing', label: t('nav.routing'), icon: GitBranch, badge: String(rules.filter((r) => r.enabled).length) },
    { to: '/settings', label: t('nav.settings'), icon: GearSix, startsGroup: true },
  ], [t, nodes, subscriptions, outbounds, rules]);

  const currentNav = navItems.find((n) => n.to === location.pathname) ?? navItems[0];

  useEffect(() => { setMobileMenuOpen(false); }, [location.key]);
  useEffect(() => {
    if (!mobileMenuOpen) return;
    const desktop = window.matchMedia('(min-width: 1024px)');
    const closeOnDesktop = () => { if (desktop.matches) setMobileMenuOpen(false); };
    desktop.addEventListener('change', closeOnDesktop);
    return () => desktop.removeEventListener('change', closeOnDesktop);
  }, [mobileMenuOpen]);

  useEffect(() => {
    const onKeyDown = (e: KeyboardEvent) => {
      if (e.key === 'Escape') setMobileMenuOpen(false);
      if (!cmdOpen && document.querySelector('dialog[open]')) return;
      if ((e.metaKey || e.ctrlKey) && e.key.toLowerCase() === 'k') {
        e.preventDefault();
        setCmdIndex(0);
        setMobileMenuOpen(false);
        setCmdOpen((prev) => !prev);
      }
    };
    window.addEventListener('keydown', onKeyDown);
    return () => window.removeEventListener('keydown', onKeyDown);
  }, [cmdOpen]);

  useEffect(() => {
    if (cmdOpen) cmdInput.current?.focus({ preventScroll: true });
  }, [cmdOpen]);

  const paletteItems = useMemo<PaletteEntry[]>(() => {
    if (!cmdOpen) return [];
    const base: PaletteEntry[] = [
      { id: 'act:newNode', label: t('nodes.create'), meta: t('nav.nodes'), icon: PlugsConnected, run: () => navigate('/nodes?action=new') },
      ...(nodes.some((n) => n.enabled) ? [
        { id: 'act:newSub', label: t('subs.create'), meta: t('nav.subscriptions'), icon: QrCode, run: () => navigate('/subscriptions?action=new') },
      ] : []),
      { id: 'act:newOutbound', label: t('outbounds.addCustomBtn'), meta: t('nav.outbounds'), icon: ArrowCircleUp, run: () => navigate('/outbounds?action=new') },
      { id: 'act:newRule', label: t('routing.addRule'), meta: t('nav.routing'), icon: GitBranch, run: () => navigate('/routing?action=new') },
      { id: 'act:account', label: t('settings.navSecurity'), meta: t('settings.newPassword'), icon: GearSix, run: () => navigate('/settings?tab=security') },
      ...navItems.map((n) => ({ id: `nav:${n.to}`, label: n.label, meta: n.to, icon: n.icon, run: () => navigate(n.to) })),
      { id: 'act:updates', label: t('update.title'), meta: FULL_NAME, icon: ArrowsClockwise, run: openUpdates },
      { id: 'view:connections', label: t('overview.tabConnections'), meta: t('nav.overview'), icon: PlugsConnected, run: () => navigate('/?tab=connections') },
      { id: 'view:logs', label: t('overview.tabLogs'), meta: t('nav.overview'), icon: SquaresFour, run: () => navigate('/?tab=logs') },
      ...([['network','settings.tabNetwork'],['certs','settings.tabCerts'],['backup','settings.navNotifyBackup'],['appearance','settings.navAppearance'],['billing','settings.navBilling'],['core','settings.navCore'],['audit','settings.navAudit']] as const).map(([tab,key]) => ({
        id: 'settings:' + tab, label: t(key), meta: t('nav.settings'), icon: GearSix, run: () => navigate('/settings?tab=' + tab),
      })),
      ...nodes.map((n) => ({ id: 'node:' + n.id, label: n.remark, meta: ':' + n.port + ' · ' + n.protocol, icon: PlugsConnected, run: () => navigate('/nodes?share=' + encodeURIComponent(n.id)) })),
      ...subscriptions.map((s) => ({ id: 'sub:' + s.id, label: s.name, meta: s.enabled ? t('nav.subscriptions') : t('subs.disabled') + ' · ' + t('common.edit'), icon: QrCode, run: () => navigate('/subscriptions?' + (s.enabled ? 'share=' : 'edit=') + encodeURIComponent(s.id)) })),
      ...outbounds.filter(o => o.source === 'custom').map(o => ({ id: 'exit:' + o.id, label: o.name, meta: t('nav.outbounds') + ' · ' + o.tag, icon: ArrowCircleUp, run: () => navigate('/outbounds?edit=' + encodeURIComponent(o.id)) })),
      ...rules.map(r => ({ id: 'rule:' + r.id, label: ruleName(r, t('route.ads')), meta: t('nav.routing'), icon: GitBranch, run: () => navigate('/routing?edit=' + encodeURIComponent(r.id)) })),
      { id: 'act:reload', label: t('nav.reloadCore'), meta: 'sing-box', icon: ArrowsClockwise, run: () => reloadCore() },
      { id: 'act:theme', label: resolvedTheme === 'dark' ? t('header.switchToLight') : t('header.switchToDark'), meta: resolvedTheme === 'dark' ? 'Light' : 'Dark', icon: resolvedTheme === 'dark' ? Sun : Moon, run: () => toggleThemeQuick() },
    ];
    const q = cmdQuery.trim().toLowerCase();
    if (!q) return base.slice(0, 12);
    const direct = base.filter((i) => i.label.toLowerCase().includes(q));
    const related = base.filter((i) => !i.label.toLowerCase().includes(q) && i.meta.toLowerCase().includes(q));
    return [...direct, ...related];
  }, [navItems, nodes, subscriptions, outbounds, rules, cmdOpen, cmdQuery, navigate, t, reloadCore, openUpdates, resolvedTheme, toggleThemeQuick]);

  const safeCmdIndex = Math.min(cmdIndex, Math.max(0, paletteItems.length - 1));

  useEffect(() => {
    if (cmdOpen) document.getElementById('om-command-' + safeCmdIndex)?.scrollIntoView({ block: 'nearest' });
  }, [safeCmdIndex, cmdOpen]);

  const themeLabel = resolvedTheme === 'dark' ? t('header.switchToLight') : t('header.switchToDark');
  const sidebar = (
    <div className="om-sidebar-content">
      <div className="om-sidebar-brand">
        <Brand />
        <button type="button" autoFocus={mobileMenuOpen} onClick={() => setMobileMenuOpen(false)} aria-label={t('nav.closeMenu')} className="om-tool om-menu"><X size={19} /></button>
      </div>
      <nav aria-label={t('nav.mainAria')} className="om-navigation">
        {navItems.map((item) => {
          const Icon = item.icon;
          return (
            <NavLink key={item.to} to={item.to} end={item.to === '/'} onClick={() => setMobileMenuOpen(false)}
              className={({ isActive }) => cn('group om-nav-link', item.startsGroup && 'om-nav-group', isActive && 'is-active')}>
              {({ isActive }) => <>
                <span className="flex items-center gap-3 min-w-0">
                  <Icon size={20} weight={isActive ? 'fill' : 'regular'} aria-hidden="true" className="shrink-0" />
                  <span className="truncate">{item.label}</span>
                </span>
                {item.badge && <span className="min-w-5 text-center tabular-nums text-ink-muted" aria-hidden="true">{item.badge}</span>}
              </>}
            </NavLink>
          );
        })}
      </nav>
      <SidebarCard onOpen={openUpdates} available={updates.available}
        onAccount={() => { setMobileMenuOpen(false); navigate('/settings?tab=security'); }} />
    </div>
  );

  return (
    <div className="min-h-dvh bg-canvas text-ink">
      <a href="#main-content" className="visually-hidden focus:fixed focus:top-3 focus:left-3 focus:z-50 focus:rounded-lg focus:bg-brand focus:px-3 focus:py-2 focus:text-on-brand">
        {t('nav.skipToMain')}
      </a>
      <div className="flex min-h-dvh">
        <aside className="om-sidebar hidden lg:block lg:shrink-0 border-r border-border sticky top-0 h-dvh overflow-y-auto">{!mobileMenuOpen && sidebar}</aside>
        {mobileMenuOpen && (
          <div className="om-drawer fixed inset-0 z-40 flex lg:hidden">
            <div className="fixed inset-0 bg-black/50 backdrop-blur-xs" onClick={() => setMobileMenuOpen(false)} aria-hidden="true" />
            <aside className="relative z-10 w-72 max-w-[88vw] h-full overflow-y-auto border-r border-border bg-surface shadow-2xl">{sidebar}</aside>
          </div>
        )}

        <div className="flex min-w-0 flex-1 flex-col" inert={mobileMenuOpen}>
          <header className="om-topbar">
            <div className="om-wrap om-topbar-inner">
              <div className="flex min-w-0 items-center gap-2.5">
                <button type="button" onClick={() => setMobileMenuOpen(true)} aria-label={t('nav.openMenu')} aria-expanded={mobileMenuOpen} className="om-tool om-menu"><List size={22} /></button>
                <h1 className="truncate" title={currentNav.label}>{currentNav.label}</h1>
              </div>
              <div className="om-tools">
                <button type="button" aria-keyshortcuts="Control+k Meta+k" onClick={() => { setCmdIndex(0); setCmdOpen(true); }} aria-label={t('nav.quickJump')} title={t('nav.quickJump')} className="om-search">
                  <MagnifyingGlass size={18} aria-hidden="true" /><span>{t('nav.quickJump')}</span>
                </button>
                <LanguageSelect />
                <button type="button" onClick={toggleThemeQuick} title={themeLabel} aria-label={themeLabel} className="om-tool">
                  {resolvedTheme === 'dark' ? <Sun size={19} /> : <Moon size={19} />}
                </button>
              </div>
            </div>
          </header>
          <main id="main-content" className="om-wrap min-w-0 flex-1 pb-8">
            {children}
          </main>
        </div>
      </div>

      {updatesOpen && <UpdateDialog onClose={() => setUpdatesOpen(false)} value={updates} />}
      <NativeModal open={cmdOpen} onClose={() => { setCmdOpen(false); setCmdQuery(''); setCmdIndex(0); }} title={t('nav.quickJump')} closeLabel={t('modal.close')} size="sm">
        {cmdOpen && <div
          className="space-y-2.5"
          onKeyDown={(e) => {
            if (!paletteItems.length || e.nativeEvent.isComposing || !(e.target instanceof HTMLInputElement)) return;
            if (e.key === 'ArrowDown') { e.preventDefault(); setCmdIndex((p) => (p + 1) % paletteItems.length); }
            else if (e.key === 'ArrowUp') { e.preventDefault(); setCmdIndex((p) => (p - 1 + paletteItems.length) % paletteItems.length); }
            else if (e.key === 'Enter') { e.preventDefault(); paletteItems[safeCmdIndex]?.run(); setCmdOpen(false); setCmdQuery(''); }
          }}
        >
          <div className="relative">
            <MagnifyingGlass size={15} aria-hidden="true" className="pointer-events-none absolute top-1/2 left-3 -translate-y-1/2 text-ink-muted" />
            <input type="search" ref={cmdInput} aria-label={t('nav.quickJump')} autoComplete="off" value={cmdQuery} onChange={(e) => { setCmdQuery(e.target.value); setCmdIndex(0); }} placeholder={t('nav.searchModule')} className="om-input pl-9" />
          </div>
          <div className="max-h-72 overflow-y-auto space-y-1">
            {paletteItems.map((item, idx) => {
              const Icon = item.icon;
              return (
                <button
                  key={item.id} id={'om-command-' + idx}
                  type="button"
                  title={item.label}
                  onMouseMove={() => setCmdIndex(idx)}
                  onClick={() => { item.run(); setCmdOpen(false); setCmdQuery(''); }}
                  className={cn('flex w-full items-center justify-between rounded-lg px-3 py-2 text-left transition-colors', idx === safeCmdIndex ? 'bg-accent-soft text-ink' : 'hover:bg-hover')}
                >
                  <span className="flex items-center gap-2.5 body-5 text-ink min-w-0">
                    <Icon size={16} className="text-accent shrink-0" aria-hidden="true" />
                    <span className="truncate">{item.label}</span>
                  </span>
                  <span className="caption-5 text-ink-muted shrink-0 ml-2 max-w-[45%] truncate">{item.meta}</span>
                </button>
              );
            })}
            {!paletteItems.length && <div className="py-6 text-center caption-4 text-ink-muted">{t('detail.noMatches')}</div>}
          </div>
        </div>}
      </NativeModal>
      <ToastStack toasts={toasts} onDismiss={dismissToast} dismissLabel={t('toast.dismiss')} />
    </div>
  );
}
