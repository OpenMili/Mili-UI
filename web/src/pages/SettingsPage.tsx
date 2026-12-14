import { DatePicker } from '@/components/ui/DatePicker';
import { LanguageSelect, Select } from '@/components/ui/Select';
import { PageTabs } from '@/components/layout/PageTabs';
import { usePageTab } from '@/lib/usePageTab';
import { useEditorSave } from '@/lib/useEditorSave';
import React, { useEffect, useMemo, useRef, useState } from 'react';
import { QRCodeSVG } from 'qrcode.react';
import {
  ArrowsClockwise, Check, Copy, Desktop, DownloadSimple, Key, Moon, Plus,
  ShieldCheck, Sun, Trash, UploadSimple, WarningCircle,
} from '@phosphor-icons/react';
import { CURRENCY_OPTIONS, calcVpsEconomics, formatCostPerGB, usePanel } from '@/context/PanelContext';
import type { TranslationKey } from '@/i18n';
import { SHORT_NAME } from '@/lib/brand';
import { ApiError, apiClient } from '@/lib/apiClient';
import { Badge, Button, Card, ConfirmDialog, Field, NativeModal, Switch } from '@/components/ui/primitives';
import { cn, copyText, formatGB, randomHex } from '@/lib/utils';
import type { ThemePreference } from '@/lib/theme';
import type { AdminApiKey, BillingCycleUnit, CurrencyCode, IpStackMode, ManagedCertificate, PanelSettings, ShareAddressMode } from '@/types/panel';

const SETTINGS_TABS = ['security', 'network', 'certs', 'backup', 'appearance', 'billing', 'core', 'audit'] as const;
type SettingsTab = typeof SETTINGS_TABS[number];

function downloadBlob(text: string, type: string, name: string) {
  const url = URL.createObjectURL(new Blob([text], { type }));
  Object.assign(document.createElement('a'), { href: url, download: name }).click();
  URL.revokeObjectURL(url);
}

export function SettingsPage() {
  const {
    backendConnected, host, themePreference, systemTheme, setThemePreference, nodes, lastReloadedAt,
    outbounds, settings, setBillingMode, setGlobalCurrency, formatMoney, effectiveIPv6, ipv6Ready,
    updateSettings, sendTestAlert, fetchLiveSingBoxJson, importBackupJson,
    certificates, issueCertificate, renewCertificate, toggleCertAutoRenew, deleteCertificate,
    dnsUpstreams, addDnsUpstream, toggleDnsUpstream, deleteDnsUpstream, hostMappings, addHostMapping,
    deleteHostMapping, ruleSets, addRuleSet, updateAllRuleSets, deleteRuleSet, apiKeys, createApiKey, setKeyDisabled,
    revokeApiKey, auditLogs, refreshAuditLogs, clearAuditLogs, pushToast, t,
  } = usePanel();

  const [tab, setTab] = usePageTab(SETTINGS_TABS);
  const [uninstallAvailable, setUninstallAvailable] = useState(false);
  const [uninstallOpen, setUninstallOpen] = useState(false);
  const [uninstallErase, setUninstallErase] = useState('');
  const [uninstallPurge, setUninstallPurge] = useState(false);
  const [uninstallState, setUninstallState] = useState<'idle' | 'sending' | 'scheduled'>('idle');
  const canUninstall = uninstallState === 'idle' && (!uninstallPurge || uninstallErase === 'DELETE');
  const [uninstallError, setUninstallError] = useState('');

  useEffect(() => {
    if (tab !== 'security' || !backendConnected) return;
    let active = true;
    void apiClient.uninstallStatus().then(({ available }) => {
      if (active) setUninstallAvailable(available);
    }).catch(() => { if (active) setUninstallAvailable(false); });
    return () => { active = false; };
  }, [tab, backendConnected]);

  const closeUninstall = () => {
    if (uninstallState === 'sending') return;
    setUninstallOpen(false);
    setUninstallErase('');
    setUninstallPurge(false);
    setUninstallError('');
  };

  const confirmUninstall = async (event: React.FormEvent<HTMLFormElement>) => {
    event.preventDefault();
    if (!canUninstall) return;
    setUninstallState('sending');
    setUninstallError('');
    try {
      const result = await apiClient.uninstallPanel(uninstallPurge, uninstallErase);
      if (!result.scheduled) throw new Error(t('settings.uninstallFailed'));
      setUninstallState('scheduled');
    } catch (error) {
      setUninstallState('idle');
      setUninstallError(error instanceof ApiError && error.status === 401
        ? t('settings.uninstallSessionError')
        : error instanceof Error ? error.message : t('settings.uninstallFailed'));
    } finally {
      setUninstallErase('');
    }
  };

  const [quotaGB, setQuotaGB] = useState(String(settings.monthlyQuotaGB));
  const [resetDay, setResetDay] = useState(String(settings.billingResetDay));
  const [vpsPrice, setVpsPrice] = useState(String(settings.vpsPrice));
  const [vpsCycle, setVpsCycle] = useState<BillingCycleUnit>(settings.vpsBillingCycle);
  const [vpsExpires, setVpsExpires] = useState(settings.vpsExpiresAt);
  const [alertPct, setAlertPct] = useState(String(settings.alertThresholdPct));
  const [shareHost, setShareHost] = useState(settings.customShareHost || '');
  const [shareHostV6, setShareHostV6] = useState(settings.customShareHostV6 || '');
  const [ipv6Cidr, setIpv6Cidr] = useState(settings.ipv6SubnetCidr);

  const [certOpen, setCertOpen] = useState(false);
  const [certMode, setCertMode] = useState<'acme' | 'manual' | 'self-signed'>('acme');
  const [certDomain, setCertDomain] = useState('');
  const [certAcme, setCertAcme] = useState<'acme-dns' | 'acme-http'>('acme-http');
  const [certError, setCertError] = useState('');
  const [certKeyType, setCertKeyType] = useState<'EC-256' | 'RSA-2048'>('EC-256');
  const [certToken, setCertToken] = useState('');
  const [certPem, setCertPem] = useState('');
  const [certKey, setCertKey] = useState('');
  const [inspectCert, setInspectCert] = useState<ManagedCertificate | null>(null);
  const [renewingId, setRenewingId] = useState<string | null>(null);
  const [issuingCert, setIssuingCert] = useState(false);
  const closeCertificate = () => {
    setCertOpen(false);
    setCertError('');
    setCertDomain('');
    setCertToken('');
    setCertPem('');
    setCertKey('');
    setCertMode('acme');
    setCertAcme('acme-http');
    setCertKeyType('EC-256');
  };

  const [dnsOpen, setDnsOpen] = useState(false);
  const [dnsTag, setDnsTag] = useState('');
  const [dnsAddr, setDnsAddr] = useState('https://1.0.0.1/dns-query');
  const [dnsDetour, setDnsDetour] = useState('direct');
  const [hostDomain, setHostDomain] = useState('');
  const [hostIp, setHostIp] = useState('');

  const [adminUser, setAdminUser] = useState(settings.adminUsername);
  const editor = useEditorSave();
  const [securitySaving, setSecuritySaving] = useState(false);
  const [newPass, setNewPass] = useState('');
  const [webPath, setWebPath] = useState(settings.webPath);
  const [listenPort, setListenPort] = useState(String(settings.listenPort));
  const [ipWl, setIpWl] = useState(settings.loginIpWhitelist);
  const [f2bT, setF2bT] = useState(String(settings.fail2banThreshold));
  const [f2bM, setF2bM] = useState(String(settings.fail2banBanMinutes));
  const [totpCode, setTotpCode] = useState('');
  const [totpError, setTotpError] = useState(false);
  const openTotp = () => { setTotpCode(''); setTotpError(false); setTotpOpen(true); };
  const [totpOpen, setTotpOpen] = useState(false);
  const [keyOpen, setKeyOpen] = useState(false);
  const [keyName, setKeyName] = useState('');
  const [keyScope, setKeyScope] = useState<AdminApiKey['scope']>('read');
  const [keyExpiry,setKeyExpiry]=useState('');
  const [freshKey, setFreshKey] = useState<string | null>(null);

  const [jsonRequest, setJsonRequest] = useState(0);
  const [liveJson, setLiveJson] = useState<string | null>(null);
  const [loadingJson, setLoadingJson] = useState(false);
  const [copiedJson, setCopiedJson] = useState(false);
  const [updatingGeo, setUpdatingGeo] = useState(false);
  const [rsOpen, setRsOpen] = useState(false);
  const [rsTag, setRsTag] = useState('');
  const [rsUrl, setRsUrl] = useState('');

  const [tgToken, setTgToken] = useState(settings.telegramBotToken);
  const [tgChat, setTgChat] = useState(settings.telegramChatId);
  const [whUrl, setWhUrl] = useState(settings.webhookUrl);
  const [delCert, setDelCert] = useState<ManagedCertificate | null>(null);
  const [revKey, setRevKey] = useState<AdminApiKey | null>(null);
  const [clearAuditOpen, setClearAuditOpen] = useState(false);
  const fileRef = useRef<HTMLInputElement>(null);
  const [restoring, setRestoring] = useState(false);
  const [showMesh, setShowMesh] = useState(false);
  const [confirmation, setConfirmation] = useState<{
    title: string; description: string; action: string; run: () => unknown;
  } | null>(null);
  const askDelete = (name: string, run: () => unknown) => setConfirmation({
    title: t('common.confirmDelete'), description: t('review.remove', { name }), action: t('common.delete'), run,
  });
  const chooseBackup = (file?: File) => {
    if (!file || restoring) return;
    if (!file.size || file.size > 64 * 1024 * 1024) {
      pushToast({ tone: 'danger', title: t(file.size ? 'review.backupSize' : 'toast.backupImportErr') });
      return;
    }
    setConfirmation({
      title: t('settings.importRestoreBtn'), description: t('review.restore', { name: file.name }),
      action: t('settings.importRestoreBtn'), run: async () => {
        setRestoring(true);
        try { await importBackupJson(await file.text()); }
        catch { pushToast({ tone: 'danger', title: t('toast.backupImportErr') }); }
        finally { setRestoring(false); }
      },
    });
  };
  const dnsLabel = (mode: string) => {
    if (!['prefer_ipv4', 'prefer_ipv6', 'ipv4_only', 'ipv6_only'].includes(mode)) return mode;
    return t(mode.startsWith('prefer') ? 'review.preferIP' : 'review.onlyIP', { ip: mode.includes('ipv6') ? 'IPv6' : 'IPv4' });
  };

  useEffect(() => {
    setQuotaGB(String(settings.monthlyQuotaGB)); setResetDay(String(settings.billingResetDay));
    setVpsPrice(String(settings.vpsPrice)); setVpsCycle(settings.vpsBillingCycle);
    setVpsExpires(settings.vpsExpiresAt); setAlertPct(String(settings.alertThresholdPct));
  }, [settings.monthlyQuotaGB, settings.billingResetDay, settings.vpsPrice, settings.vpsBillingCycle, settings.vpsExpiresAt, settings.alertThresholdPct]);

  useEffect(() => {
    setShareHost(settings.customShareHost || ''); setShareHostV6(settings.customShareHostV6 || ''); setIpv6Cidr(settings.ipv6SubnetCidr);
  }, [settings.customShareHost, settings.customShareHostV6, settings.ipv6SubnetCidr]);

  useEffect(() => {
    setAdminUser(settings.adminUsername); setWebPath(settings.webPath); setListenPort(String(settings.listenPort));
    setIpWl(settings.loginIpWhitelist); setF2bT(String(settings.fail2banThreshold)); setF2bM(String(settings.fail2banBanMinutes));
  }, [settings.adminUsername, settings.webPath, settings.listenPort, settings.loginIpWhitelist, settings.fail2banThreshold, settings.fail2banBanMinutes]);

  useEffect(() => { setShowMesh(false); }, [tab, settings.privateMeshToken]);
  useEffect(() => { setTgToken(settings.telegramBotToken); setTgChat(settings.telegramChatId); setWhUrl(settings.webhookUrl); }, [settings.telegramBotToken, settings.telegramChatId, settings.webhookUrl]);
  useEffect(() => { if (tab === 'audit' && backendConnected) void refreshAuditLogs(); }, [tab, backendConnected, refreshAuditLogs]);

  useEffect(() => {
    setLiveJson(null);
    setCopiedJson(false);
    if (tab !== 'core' || !backendConnected) return;
    let active = true;
    setLoadingJson(true);
    void fetchLiveSingBoxJson().then((json) => {
      if (!active) return;
      setLiveJson(json?.trim() || null);
      setLoadingJson(false);
    });
    return () => { active = false; };
  }, [tab, backendConnected, jsonRequest, fetchLiveSingBoxJson, lastReloadedAt, certificates, dnsUpstreams, hostMappings, ruleSets, settings.logLevel, settings.dnsStrategy, settings.sniffEnabled]);

  const isBillingDirty = quotaGB !== String(settings.monthlyQuotaGB) || resetDay !== String(settings.billingResetDay) || vpsPrice !== String(settings.vpsPrice) || vpsCycle !== settings.vpsBillingCycle || vpsExpires !== settings.vpsExpiresAt || alertPct !== String(settings.alertThresholdPct);
  const isNetworkDirty = shareHost.trim() !== (settings.customShareHost || '') || shareHostV6.trim().replace(/^\[|\]$/g, '') !== (settings.customShareHostV6 || '') || ipv6Cidr.trim() !== settings.ipv6SubnetCidr;
  const isSecurityDirty = adminUser !== settings.adminUsername || newPass.length > 0 || webPath !== settings.webPath || listenPort !== String(settings.listenPort) || ipWl !== settings.loginIpWhitelist || f2bT !== String(settings.fail2banThreshold) || f2bM !== String(settings.fail2banBanMinutes);
  const isNotifyDirty = tgToken !== settings.telegramBotToken || tgChat !== settings.telegramChatId || whUrl !== settings.webhookUrl;

  const draftEcon = useMemo(() => calcVpsEconomics({
    ...settings, monthlyQuotaGB: Math.max(0, Number(quotaGB) || 0), billingResetDay: Math.min(28, Math.max(1, Number(resetDay) || 1)),
    vpsPrice: Math.max(0, Number(vpsPrice) || 0), vpsBillingCycle: vpsCycle, vpsExpiresAt: vpsExpires,
  }), [settings, quotaGB, resetDay, vpsPrice, vpsCycle, vpsExpires]);

  const displayJson = liveJson ?? '';
  const totpUri = `otpauth://totp/${SHORT_NAME}:${encodeURIComponent(settings.adminUsername + '@' + host.hostname)}?secret=${settings.twoFactorSecret}&issuer=${SHORT_NAME}`;

  const sections: Record<SettingsTab, { label: string; dirty?: boolean }> = {
    security: { label: t('settings.navSecurity'), dirty: isSecurityDirty },
    network: { label: t('settings.tabNetwork'), dirty: isNetworkDirty },
    certs: { label: t('settings.tabCerts') },
    backup: { label: t('settings.navNotifyBackup'), dirty: isNotifyDirty },
    appearance: { label: t('settings.navAppearance') },
    billing: { label: t('settings.navBilling'), dirty: isBillingDirty },
    core: { label: t('settings.navCore') },
    audit: { label: t('settings.navAudit') },
  };

  const themeOpts: { id: ThemePreference; label: string; icon: React.ComponentType<{ size?: number }> }[] = [
    { id: 'system', label: t('settings.themeSystem', { theme: systemTheme === 'dark' ? t('settings.themeDark') : t('settings.themeLight') }), icon: Desktop },
    { id: 'light', label: t('settings.themeLight'), icon: Sun },
    { id: 'dark', label: t('settings.themeDark'), icon: Moon },
  ];

  const copyFeedback = async (val: string, okMsg?: string) => {
    const ok = await copyText(val);
    pushToast({ tone: ok ? 'success' : 'danger', title: ok ? (okMsg || t('common.copied')) : t('common.copyFailed') });
    return ok;
  };

  return (
    <PageTabs<SettingsTab>
      ariaLabel={t('nav.settings')}
      tabClassName="om-settings-tabs"
      value={tab}
      onChange={setTab}
      items={SETTINGS_TABS.map((id) => ({ id, ...sections[id], title: sections[id].dirty ? t('settings.unsavedBar') : undefined }))}
      actions={<>
        {tab === 'certs' && <Button variant="primary" size="sm" onClick={() => setCertOpen(true)}><Plus size={14} weight="bold" aria-hidden="true" />{t('settings.issueCertBtn')}</Button>}
        {tab === 'network' && <Button variant="primary" size="sm" onClick={() => { editor.setError(''); setDnsOpen(true); }}><Plus size={14} weight="bold" aria-hidden="true" />{t('settings.addDnsBtn')}</Button>}
        {tab === 'audit' && (
          <div className="flex flex-wrap items-center gap-2">
            <Button variant="secondary" size="sm" disabled={!auditLogs.length} onClick={() => {
              const cell = (v: string) => '"' + String(v ?? '').replace(/^(?=\s*[=+@-])/, "'").replace(/"/g, '""') + '"';
              const rows = auditLogs.map((l) => [l.time, l.actor, l.ip, l.action, l.target, l.result].map(cell).join(','));
              downloadBlob('\uFEFF' + ['time,actor,ip,action,target,result', ...rows].join('\r\n'), 'text/csv;charset=utf-8', `${SHORT_NAME}-audit.csv`);
              pushToast({ tone: 'success', title: t('toast.auditCsvExported') });
            }}><DownloadSimple size={14} aria-hidden="true" />{t('settings.exportCsvBtn')}</Button>
            <Button variant="ghost" size="sm" disabled={!auditLogs.length} onClick={() => setClearAuditOpen(true)}>{t('settings.clearAuditBtn')}</Button>
          </div>
        )}
      </>}
    >
        {tab === 'appearance' && (
          <Card className="divide-y divide-border overflow-hidden">
            <div className="p-4 space-y-3">
              <div className="body-5 text-ink">{t('settings.langCurrencyTitle')}</div>
              <div className="grid grid-cols-1 gap-3 sm:grid-cols-2">
                <Field id="s-lang" label={t('header.language')}>
                  <LanguageSelect compact={false} />
                </Field>
                <Field id="s-global-currency" label={t('settings.currencyLabel')}>
                  <Select
                    id="s-global-currency"
                    aria-label={t('settings.currencyLabel')}
                    value={settings.vpsCurrency}
                    onValueChange={(value) => setGlobalCurrency(value as CurrencyCode)}
                    className="text-xs font-mono"
                    options={CURRENCY_OPTIONS.map((o) => ({ value: o.code, label: t(o.labelKey as TranslationKey) }))}
                  />
                </Field>
              </div>
            </div>

            <div className="flex flex-wrap items-center justify-between gap-3 px-4 py-3">
              <span className="body-5 text-ink">{t('settings.themeLangTz')}</span>
              <div className="flex flex-wrap items-center gap-2">
                {themeOpts.map((o) => {
                  const Icon = o.icon;
                  return (
                    <button key={o.id} type="button" aria-pressed={themePreference === o.id} onClick={() => setThemePreference(o.id)} className={cn('inline-flex items-center gap-1.5 rounded-lg border px-2.5 py-1 caption-4', themePreference === o.id ? 'border-accent bg-accent-soft text-accent' : 'border-border bg-surface text-ink-secondary hover:text-ink')}>
                      <Icon size={14} />{o.label}
                    </button>
                  );
                })}
                <Select
                  aria-label={t('control.timezone')}
                  value={settings.timezone}
                  onValueChange={(value) => updateSettings({ timezone: value })}
                  className="w-36 py-1 font-mono text-xs"
                  options={[
                    { value: 'Asia/Shanghai', label: 'Asia/Shanghai' },
                    { value: 'Asia/Tokyo', label: 'Asia/Tokyo' },
                    { value: 'UTC', label: 'UTC' },
                    { value: 'America/Los_Angeles', label: 'America/LA' },
                  ]}
                />
              </div>
            </div>

            <div className="flex flex-wrap items-center justify-between gap-3 px-4 py-3">
              <span className="body-5 text-ink">{t('outbounds.marketToggle')}</span>
              <Switch checked={Boolean(settings.showMarketplace)} onChange={(v) => updateSettings({ showMarketplace: v })} label={t('outbounds.marketToggle')} />
            </div>
          </Card>
        )}

        {tab === 'billing' && (
          <Card className="divide-y divide-border overflow-hidden">
            <div className="flex flex-wrap items-center justify-between gap-3 px-4 py-3">
              <span className="body-5 text-ink">{t('settings.billingLabel')}</span>
              <div className="flex flex-wrap gap-2">
                {([['unidirectional', t('settings.billingUniDesc')], ['bidirectional', t('settings.billingBiDesc')]] as const).map(([id, label]) => (
                  <button key={id} type="button" aria-pressed={settings.billingMode === id} onClick={() => setBillingMode(id)} className={cn('rounded-lg border px-3 py-1 caption-4', settings.billingMode === id ? 'border-accent bg-accent-soft text-accent' : 'border-border bg-surface text-ink-secondary hover:text-ink')}>
                    {label}
                  </button>
                ))}
              </div>
            </div>

            <form className="p-4 space-y-3" onSubmit={(e) => {
              e.preventDefault();
              updateSettings({
                monthlyQuotaGB: Math.max(0, Number(quotaGB) || 0), billingResetDay: Math.min(28, Math.max(1, Number(resetDay) || 1)),
                vpsPrice: Math.max(0, Number(vpsPrice) || 0), vpsBillingCycle: vpsCycle, vpsExpiresAt: vpsExpires,
                alertThresholdPct: Math.min(100, Math.max(50, Number(alertPct) || 85)),
              });
            }}>
              <div className="grid grid-cols-1 gap-3 sm:grid-cols-2 lg:grid-cols-3">
                <Field id="s-price" label={t('settings.vpsPrice')}>
                  <div className="flex gap-1.5">
                    <Select
                      aria-label={t('settings.currencyLabel')}
                      value={settings.vpsCurrency}
                      onValueChange={(value) => setGlobalCurrency(value as CurrencyCode)}
                      className="w-24 shrink-0 px-1.5 font-mono text-xs"
                      options={CURRENCY_OPTIONS.map((o) => ({ value: o.code, label: o.symbol + ' ' + o.code }))}
                    />
                    <input id="s-price" type="number" required step="0.01" min={0} value={vpsPrice} onChange={(e) => setVpsPrice(e.target.value)} className="om-input font-mono tabular-nums text-xs" />
                  </div>
                </Field>
                <Field id="s-cycle" label={t('settings.vpsCycle')}>
                  <Select
                    id="s-cycle"
                    value={vpsCycle}
                    onValueChange={(value) => setVpsCycle(value as BillingCycleUnit)}
                    className="text-xs"
                    options={[
                      { value: 'monthly', label: t('settings.cycleMonthly') },
                      { value: 'quarterly', label: t('settings.cycleQuarterly') },
                      { value: 'yearly', label: t('settings.cycleYearly') },
                    ]}
                  />
                </Field>
                <Field id="s-quota" label={t('settings.monthQuotaGB')}><input id="s-quota" type="number" required step="any" min={0} value={quotaGB} onChange={(e) => setQuotaGB(e.target.value)} className="om-input font-mono tabular-nums text-xs" /></Field>
                <Field id="s-resetday" label={t('settings.resetDay')}><input id="s-resetday" type="number" required min={1} max={28} value={resetDay} onChange={(e) => setResetDay(e.target.value)} className="om-input font-mono tabular-nums text-xs" /></Field>
                <Field id="s-expire" label={t('settings.vpsExpiresAt')}>
                  <DatePicker id="s-expire" label={t('settings.vpsExpiresAt')} value={vpsExpires} onChange={setVpsExpires} />
                </Field>
                <Field id="s-alert" label={t('settings.alertThreshold')}><input id="s-alert" type="number" required min={50} max={100} value={alertPct} onChange={(e) => setAlertPct(e.target.value)} className="om-input font-mono tabular-nums text-xs" /></Field>
              </div>

              <div className="flex flex-wrap items-center justify-between gap-2 rounded-xl border border-border bg-muted px-3.5 py-2.5">
                <div className="flex flex-wrap items-center gap-3 font-mono caption-4">
                  <span className="text-ink">{t('settings.costPerGB')}<strong className="text-accent">{formatCostPerGB(draftEcon.costPerGB, settings.vpsCurrency)} / GB</strong></span>
                  <span className="text-ink-secondary">{t('settings.monthlyAvg')} {formatMoney(draftEcon.monthlyCost)}</span>
                  <span className="text-ink-secondary">{t('settings.effectiveAvail')} {formatGB(draftEcon.effectiveProxyQuotaGB)} ({settings.billingMode === 'bidirectional' ? t('overview.billingBi') : t('overview.billingUni')})</span>
                  {draftEcon.daysUntilExpiry !== null && <Badge tone="neutral">{t('overview.kpiExpiry', { days: draftEcon.daysUntilExpiry })}</Badge>}
                  <Badge tone="neutral">{t('overview.kpiReset', { days: draftEcon.daysUntilReset })}</Badge>
                </div>
                <div className="flex items-center gap-2">
                  {isBillingDirty && (
                    <>
                      <span className="caption-5 text-warning hidden sm:inline">{t('settings.unsavedBar')}</span>
                      <Button variant="ghost" size="sm" onClick={() => { setQuotaGB(String(settings.monthlyQuotaGB)); setResetDay(String(settings.billingResetDay)); setVpsPrice(String(settings.vpsPrice)); setVpsCycle(settings.vpsBillingCycle); setVpsExpires(settings.vpsExpiresAt); setAlertPct(String(settings.alertThresholdPct)); }}>
                        {t('settings.discardBtn')}
                      </Button>
                    </>
                  )}
                  <Button variant="primary" size="sm" type="submit" disabled={!isBillingDirty}>{t('settings.saveBillingBtn')}</Button>
                </div>
              </div>

              <div className="flex flex-wrap items-center justify-between gap-3 rounded-lg border border-border bg-muted/40 px-3 py-2">
                <span className="caption-4 text-ink">{t('plus.protection')}</span>
                <Switch checked={settings.autoSuspendOnQuota} onChange={(v) => updateSettings({ autoSuspendOnQuota: v })} label={t('settings.autoSuspendAria')} />
              </div>
            </form>
          </Card>
        )}

        {tab === 'certs' && (
          <div className="space-y-4">
            <Card className="om-cert-bindings">
              <div>
                <label htmlFor="panel-cert">{t('settings.panelHttpsCert')}</label>
                <Select id="panel-cert"
                  aria-label={t('settings.panelHttpsCert')}
                  value={settings.panelCertId || 'none'}
                  onValueChange={(value) => updateSettings({ panelCertId: value === 'none' ? null : value })}
                  className="w-full text-sm"
                  options={[
                    { value: 'none', label: t('settings.unboundHttp') },
                    ...certificates.map((c) => ({ value: c.id, label: c.domain, disabled:c.status==='error'||c.daysRemaining < 0 })),
                  ]}
                />
              </div>
              <div>
                <label htmlFor="sub-cert">{t('settings.subHttpsCert')}</label>
                <Select id="sub-cert"
                  aria-label={t('settings.subHttpsCert')}
                  value={settings.subCertId || 'none'}
                  onValueChange={(value) => updateSettings({ subCertId: value === 'none' ? null : value })}
                  className="w-full text-sm"
                  options={[
                    { value: 'none', label: t('settings.followPanelCert') },
                    ...certificates.map((c) => ({ value: c.id, label: c.domain, disabled:c.status==='error'||c.daysRemaining < 0 })),
                  ]}
                />
              </div>
            </Card>

            <Card className="overflow-hidden">
              <div tabIndex={0} role="region" aria-label={t('settings.tabCerts')} className="om-table-wrapper om-cert-table">
                <table className="om-table om-table-stackable">
                  <thead>
                    <tr className="caption-4">
                      <th>{t('settings.certColDomain')}</th><th>{t('settings.certColMethod')}</th><th>{t('settings.certColExpiry')}</th><th>{t('settings.certColBound')}</th><th>{t('settings.certColAutoRenew')}</th><th className="text-right">{t('common.actions')}</th>
                    </tr>
                  </thead>
                  <tbody>
                    {certificates.map((c) => {
                      const bound = Array.from(new Set([
                        ...(settings.panelCertId === c.id ? [t('settings.panelHttpsCert')] : []),
                        ...(settings.subCertId === c.id ? [t('settings.subHttpsCert')] : []),
                        ...nodes.filter((n) => n.credentials.certId === c.id).map((n) => n.remark),
                        ...c.usedBy,
                      ]));
                      return (
                        <tr key={c.id} className="hover:bg-hover/40">
                          <th><div className="flex flex-wrap items-center gap-2"><span className="font-mono body-5 text-ink [overflow-wrap:anywhere]">{c.domain}</span><Badge tone="neutral">{c.keyType}</Badge></div></th>
                          <td data-label={t('settings.certColMethod')}>
                            <div className="flex items-center gap-1.5 whitespace-nowrap">
                              <Badge tone="accent">{c.method === 'acme-dns' ? `DNS-01 (${c.dnsProvider})` : c.method === 'acme-http' ? 'HTTP-01' : c.method === 'manual' ? t('settings.certMethodManual') : t('settings.certMethodSelf')}</Badge>
                              <span className="caption-5 text-ink-muted">{c.untrusted ? t('plus.legacyCert') : c.ca}</span>
                            </div>
                          </td>
                          <td data-label={t('settings.certColExpiry')}>
                            <div className="flex flex-wrap items-center gap-1.5 font-mono tabular-nums">
                              <span className="caption-4 text-ink whitespace-nowrap">{c.expiresAt}</span>
                              <Badge tone={c.status === 'error' || c.daysRemaining < 0 ? 'danger' : c.daysRemaining <= 20 ? 'warning' : 'success'}>{c.daysRemaining < 0 ? t('review.expiredCert') : t('nodes.certDaysLeft', { days: c.daysRemaining })}</Badge>
                              {c.renewalError && <span className="text-danger text-xs whitespace-normal" title={c.renewalError}>{t('plus.renewFail')}</span>}
                            </div>
                          </td>
                          <td data-label={t('settings.certColBound')}><span className="caption-5 text-ink-secondary">{bound.length ? bound.join(' · ') : t('settings.certUnbound')}</span></td>
                          <td data-label={t('settings.certColAutoRenew')}><Switch checked={c.autoRenew} disabled={c.method === 'manual' || c.method === 'self-signed' || Boolean(c.untrusted && !c.autoRenew)} onChange={() => toggleCertAutoRenew(c.id)} label={`${t('settings.certColAutoRenew')} ${c.domain}`} /></td>
                          <td data-label={t('common.actions')} className="text-right">
                            <div className="inline-flex items-center gap-1">
                              {(c.method === 'acme-dns' || c.method === 'acme-http') && (
                                <Button variant="secondary" size="sm" disabled={renewingId === c.id} onClick={async () => { setRenewingId(c.id); try { await renewCertificate(c.id); } finally { setRenewingId(null); } }}>
                                  <ArrowsClockwise size={13} aria-hidden="true" className={cn(renewingId === c.id && 'animate-spin')} />{t('settings.certRenew')}
                                </Button>
                              )}
                              <Button variant="ghost" size="sm" onClick={() => setInspectCert(c)}>{t('settings.certPath')}</Button>
                              <Button variant="ghost" size="icon" onClick={() => setDelCert(c)} aria-label={`${t('common.delete')} ${c.domain}`} className="h-8 w-8 text-ink-muted hover:text-danger"><Trash size={14} aria-hidden="true" /></Button>
                            </div>
                          </td>
                        </tr>
                      );
                    })}
                    {!certificates.length && (
                      <tr><td colSpan={6} className="py-10 text-center">
                        <div className="flex flex-col items-center gap-2">
                          <span className="caption-3 text-ink-muted">{t('review.emptyCert')}</span>
                        </div>
                      </td></tr>
                    )}
                  </tbody>
                </table>
              </div>
            </Card>
          </div>
        )}

        {tab === 'network' && (
          <div className="space-y-4">
            <Card className="p-4 space-y-3">
              <div className="grid grid-cols-1 gap-3 md:grid-cols-2">
                <div className="space-y-1.5">
                  <div className="flex flex-wrap items-center justify-between gap-2">
                    <label htmlFor="s-custom-host" className="caption-4 text-ink">{t('settings.customShareHost')}</label>
                    {host.ipv4IsPrivate && !settings.customShareHost?.trim() && <Badge tone="warning">{t('host.privateIpWarn')}: {host.publicIPv4}</Badge>}
                  </div>
                  <input id="s-custom-host" type="text" value={shareHost} onChange={(e) => setShareHost(e.target.value)} placeholder={settings.customShareHost ? t('settings.customShareHostPh') : host.publicIPv4 || t('settings.customShareHostPh')} className="om-input font-mono text-xs" />
                </div>
                <div className="space-y-1.5">
                  <label htmlFor="s-custom-host-v6" className="caption-4 text-ink">{t('settings.customShareHostV6')}</label>
                  <input id="s-custom-host-v6" type="text" value={shareHostV6} onChange={(e) => setShareHostV6(e.target.value)} placeholder={host.publicIPv6 || t('settings.customShareHostV6Ph')} className="om-input font-mono text-xs" />
                </div>
              </div>
              <div className="flex flex-wrap items-end justify-between gap-3">
                <Field label={t('settings.ipv6Subnet')} id="s-ipv6-subnet" className="flex-1 min-w-40">
                  <input id="s-ipv6-subnet" type="text" value={ipv6Cidr} onChange={(e) => setIpv6Cidr(e.target.value)} className="om-input font-mono text-xs" />
                </Field>
                <div className="om-settings-actions ml-auto">
                  {isNetworkDirty && <Button variant="ghost" size="sm" onClick={() => { setShareHost(settings.customShareHost || ''); setShareHostV6(settings.customShareHostV6 || ''); setIpv6Cidr(settings.ipv6SubnetCidr); }}>{t('settings.discardBtn')}</Button>}
                  <Button variant="primary" size="sm" disabled={!isNetworkDirty} onClick={() => updateSettings({ customShareHost: shareHost.trim(), customShareHostV6: shareHostV6.trim().replace(/^\[|\]$/g, ''), ipv6SubnetCidr: ipv6Cidr.trim() })}>{t('common.save')}</Button>
                </div>
              </div>
            </Card>

            <Card className="divide-y divide-border overflow-hidden">
              <div className="flex flex-wrap items-center justify-between gap-3 px-4 py-3">
                <div className="flex flex-wrap items-center gap-2.5">
                  <span className="body-5 text-ink">{t('settings.ipv6Toggle')}</span>
                  <Badge tone={ipv6Ready ? 'success' : 'neutral'} dot>{effectiveIPv6 || t('settings.ipv6NoHost')}</Badge>
                </div>
                <Switch checked={settings.ipv6Enabled} onChange={(v) => updateSettings({ ipv6Enabled: v })} label={t('settings.ipv6Toggle')} />
              </div>
              <div className="grid grid-cols-1 divide-y sm:divide-y-0 sm:divide-x divide-border sm:grid-cols-2">
                <div className="flex items-center justify-between gap-2 px-4 py-3">
                  <span className="body-5 text-ink">{t('settings.defaultNodeListen')}</span>
                  <Select
                    aria-label={t('settings.defaultNodeListen')}
                    value={settings.ipv6Enabled ? settings.defaultListenMode : 'v4'}
                    disabled={!settings.ipv6Enabled}
                    onValueChange={(value) => updateSettings({ defaultListenMode: value as IpStackMode })}
                    className="w-36 py-1 font-mono text-xs"
                    options={[
                      { value: 'dual', label: t('nodes.stackOptionDual') },
                      { value: 'v4', label: t('nodes.stackOptionV4') },
                      { value: 'v6', label: t('nodes.stackOptionV6') },
                    ]}
                  />
                </div>
                <div className="flex items-center justify-between gap-2 px-4 py-3">
                  <span className="body-5 text-ink">{t('settings.defaultShareAddr')}</span>
                  <Select
                    aria-label={t('settings.defaultShareAddr')}
                    value={settings.defaultShareAddress}
                    onValueChange={(value) => updateSettings({ defaultShareAddress: value as ShareAddressMode })}
                    className="w-36 py-1 font-mono text-xs"
                    options={[
                      { value: 'ipv4', label: 'IPv4' },
                      { value: 'ipv6', label: 'IPv6', disabled: !settings.ipv6Enabled },
                      { value: 'dual', label: t('settings.shareDual'), disabled: !settings.ipv6Enabled },
                      { value: 'domain', label: t('settings.shareDomain') },
                    ]}
                  />
                </div>
              </div>
            </Card>

            <Card className="divide-y divide-border overflow-hidden">
              {host.inContainer && (
                <div className="flex flex-wrap items-center justify-between gap-2 bg-warning/10 px-4 py-2 caption-5 text-warning">
                  <span className="inline-flex items-center gap-1.5"><WarningCircle size={14} aria-hidden="true" />{t('settings.containerReadOnly')}</span>
                  <code className="font-mono text-[11px] text-ink-secondary">sysctl -w net.ipv4.tcp_congestion_control=bbr</code>
                </div>
              )}
              <div className="grid grid-cols-1 divide-y sm:divide-y-0 sm:divide-x divide-border sm:grid-cols-3">
                <div className="flex items-center justify-between gap-2 px-4 py-3">
                  <span className="body-5 text-ink">{t('settings.bbrLabel')}</span>
                  <Select
                    aria-label={t('settings.bbrLabel')}
                    value={settings.bbrMode}
                    disabled={Boolean(host.inContainer)}
                    onValueChange={(value) => updateSettings({ bbrMode: value as PanelSettings['bbrMode'] })}
                    className="w-28 py-1 font-mono text-xs"
                    options={[
                      { value: 'bbr2', label: 'BBR v2' },
                      { value: 'bbr', label: 'BBR' },
                      { value: 'cubic', label: 'CUBIC' },
                    ]}
                  />
                </div>
                <div className="flex items-center justify-between gap-2 px-4 py-3">
                  <span className="body-5 text-ink">{t('settings.dnsStrategyLabel')}</span>
                  <Select
                    aria-label={t('settings.dnsStrategyLabel')}
                    value={settings.dnsStrategy}
                    onValueChange={(value) => updateSettings({ dnsStrategy: value as PanelSettings['dnsStrategy'] })}
                    className="w-32 py-1 font-mono text-xs"
                    options={['prefer_ipv4', 'prefer_ipv6', 'ipv4_only', 'ipv6_only'].map((value) => ({
                      value,
                      label: dnsLabel(value),
                    }))}
                  />
                </div>
                <div className="flex items-center justify-between gap-2 px-4 py-3">
                  <span className="body-5 text-ink">{t('settings.sniffLabel')}</span>
                  <Switch checked={settings.sniffEnabled} onChange={(v) => updateSettings({ sniffEnabled: v })} label={t('settings.sniffLabel')} />
                </div>
              </div>
              <div className="flex flex-wrap items-center justify-between gap-3 px-4 py-3">
                <div className="flex items-center gap-3">
                  <span className="body-5 text-ink">{t('settings.firewallLabel')}</span>
                  <Select
                    aria-label={t('settings.firewallLabel')}
                    value={settings.firewallBackend}
                    onValueChange={(value) =>
                      updateSettings({ firewallBackend: value as PanelSettings['firewallBackend'] })
                    }
                    className="w-28 py-1 font-mono text-xs"
                    options={[
                      { value: 'ufw', label: 'UFW' },
                      { value: 'nftables', label: 'nftables' },
                      { value: 'firewalld', label: 'firewalld' },
                    ]}
                  />
                </div>
                <Switch checked={settings.autoFirewallSync} onChange={(v) => updateSettings({ autoFirewallSync: v })} label={t('settings.firewallLabel')} />
              </div>
            </Card>

            <Card className="overflow-hidden">
              <div tabIndex={0} role="region" aria-label={t('review.dnsList')} className="om-table-wrapper">
                <table className="om-table om-table-stackable">
                  <thead>
                    <tr className="caption-4"><th>{t('review.dnsName')}</th><th>{t('settings.dnsColServer')}</th><th>{t('settings.dnsColStrategy')}</th><th>{t('settings.dnsColDetour')}</th><th>{t('common.enable')}</th><th className="text-right">{t('common.actions')}</th></tr>
                  </thead>
                  <tbody>
                    {dnsUpstreams.map((d) => (
                      <tr key={d.id} className="hover:bg-hover/40">
                        <th><span className="font-mono body-5 text-ink">{d.tag}</span></th>
                        <td data-label={t('settings.dnsColServer')}><span className="font-mono caption-4 text-ink-secondary">{d.address}</span></td>
                        <td data-label={t('settings.dnsColStrategy')}><span className="font-mono caption-5 text-ink-muted">{dnsLabel(d.strategy)}</span></td>
                        <td data-label={t('settings.dnsColDetour')}><Badge tone="neutral">{d.detour === 'direct' ? t('detail.direct') : d.detour}</Badge></td>
                        <td data-label={t('common.enable')}><Switch checked={d.enabled} onChange={() => toggleDnsUpstream(d.id)} label={`${t('common.enable')} ${d.tag}`} /></td>
                        <td data-label={t('common.delete')} className="text-right"><Button variant="ghost" size="icon" onClick={() => askDelete(d.tag, () => deleteDnsUpstream(d.id))} aria-label={`${t('common.delete')} ${d.tag}`} className="h-8 w-8 text-ink-muted hover:text-danger"><Trash size={14} aria-hidden="true" /></Button></td>
                      </tr>
                    ))}
                    {!dnsUpstreams.length && <tr><td colSpan={6} className="py-8 text-center caption-3 text-ink-muted">{t('common.none')}</td></tr>}
                  </tbody>
                </table>
              </div>
            </Card>

            <Card className="divide-y divide-border overflow-hidden">
              <form className="om-host-entry" onSubmit={async (e) => { e.preventDefault(); if (!hostDomain.trim() || !hostIp.trim()) return; if (await addHostMapping(hostDomain, hostIp)) { setHostDomain(''); setHostIp(''); } }}>
                <span className="body-5 text-ink">{t('settings.hostsTitle')}</span>
                <div>
                  <input type="text" required aria-label={t('settings.hostsDomainPh')} placeholder={t('settings.hostsDomainPh')} value={hostDomain} onChange={(e) => setHostDomain(e.target.value)} className="om-input w-48 py-1 font-mono text-xs" />
                  <input type="text" required aria-label={t('settings.hostsIpPh')} placeholder={t('settings.hostsIpPh')} value={hostIp} onChange={(e) => setHostIp(e.target.value)} className="om-input w-48 py-1 font-mono text-xs" />
                  <Button variant="secondary" size="sm" disabled={!hostDomain.trim() || !hostIp.trim()} type="submit">{t('common.add')}</Button>
                </div>
              </form>
              {hostMappings.map((hm) => (
                <div key={hm.id} className="flex items-center justify-between px-4 py-2 font-mono caption-4">
                  <span className="min-w-0 [overflow-wrap:anywhere]"><span className="text-ink">{hm.domain}</span><span className="text-ink-muted mx-2">→</span><span className="text-accent">{hm.ip}</span></span>
                  <Button variant="ghost" size="icon" onClick={() => askDelete(hm.domain, () => deleteHostMapping(hm.id))} aria-label={`${t('common.delete')} ${hm.domain}`} className="h-7 w-7 text-ink-muted hover:text-danger"><Trash size={14} aria-hidden="true" /></Button>
                </div>
              ))}
            </Card>
          </div>
        )}

        {tab === 'security' && (
          <div className="space-y-4">
            <Card className="om-credentials p-5 sm:p-6">
              <h2 className="mb-5 flex items-center gap-2 text-base font-semibold"><ShieldCheck size={21} weight="duotone" className="text-accent" />{t('ui.account')}</h2>
              <form className="space-y-5" onSubmit={async (e) => {
                e.preventDefault();
                if (!e.currentTarget.checkValidity()) { e.currentTarget.reportValidity(); return; }
                if (securitySaving || !adminUser.trim() || (newPass && newPass.length < 8)) return;
                setSecuritySaving(true);
                const saved = await updateSettings({
                  adminUsername: adminUser.trim() || 'admin', webPath: webPath.trim(), listenPort: Number(listenPort),
                  loginIpWhitelist: ipWl.trim(), fail2banThreshold: Math.max(2, Number(f2bT) || 5),
                  fail2banBanMinutes: Math.max(5, Number(f2bM) || 30), ...(newPass.length >= 8 ? { newPassword: newPass } : {}),
                });
                if (saved) setNewPass('');
                setSecuritySaving(false);
              }}>
                <div className="grid grid-cols-1 gap-3 sm:grid-cols-2">
                  <Field id="s-user" label={t('settings.adminUser')}><input id="s-user" type="text" autoComplete="username" required pattern=".*\S.*" value={adminUser} onChange={(e) => setAdminUser(e.target.value)} className="om-input font-mono text-xs" /></Field>
                  <Field id="s-pwd" label={t('settings.newPassword')}><input id="s-pwd" autoComplete="new-password" type="password" aria-invalid={newPass.length > 0 && newPass.length < 8} minLength={8} placeholder={t('settings.newPasswordPh')} value={newPass} onChange={(e) => setNewPass(e.target.value)} className="om-input font-mono text-xs" />{newPass.length > 0 && newPass.length < 8 && <p className="mt-1 text-xs text-danger" role="alert">{t('settings.newPasswordPh')}</p>}</Field>
                </div>
                <details className="border-y border-border py-3" onInvalidCapture={(event) => { event.currentTarget.open = true; }}>
                  <summary className="cursor-pointer text-sm font-medium text-ink-secondary">{t('ux.advanced')} · {t('settings.webPath')} / {t('settings.listenPort')}</summary>
                  <div className="grid grid-cols-1 gap-3 sm:grid-cols-2 my-3">
                  <Field id="s-path" label={t('settings.webPath')}>
                    <input id="s-path" type="text" required pattern={'^/[a-zA-Z0-9_\\-]{3,}$'} value={webPath} onChange={(e) => setWebPath(e.target.value)} data-error="s-path-err" className="om-input font-mono text-xs" />
                    <div id="s-path-err" className="om-field-error"><WarningCircle size={13} aria-hidden="true" />{t('settings.webPathErr')}</div>
                  </Field>
                  <div>
                    <div className="flex items-center justify-between gap-1 mb-1">
                      <label htmlFor="s-port" className="block caption-5 text-ink-secondary">{t('settings.listenPort')}</label>
                      <span className="font-mono text-[10px] text-warning">{host.inContainer ? 'Docker -p' : t('settings.restartRequired')}</span>
                    </div>
                    <input id="s-port" type="number" min={1} max={65535} required disabled={Boolean(host.inContainer)} value={listenPort} onChange={(e) => setListenPort(e.target.value)} className="om-input font-mono tabular-nums text-xs" />
                  </div>
                </div>

                <div className="grid grid-cols-1 gap-3 sm:grid-cols-4">
                  <Field id="s-wl" label={t('settings.ipWhitelist')} className="sm:col-span-2"><input id="s-wl" type="text" placeholder={t('settings.ipWhitelistPh')} value={ipWl} onChange={(e) => setIpWl(e.target.value)} className="om-input font-mono text-xs" /></Field>
                  <Field id="s-f2b-t" label={t('settings.f2bThreshold')}><input id="s-f2b-t" type="number" required min={2} max={20} value={f2bT} onChange={(e) => setF2bT(e.target.value)} className="om-input font-mono tabular-nums text-xs" /></Field>
                  <Field id="s-f2b-m" label={t('settings.f2bMinutes')}><input id="s-f2b-m" type="number" required min={5} max={1440} value={f2bM} onChange={(e) => setF2bM(e.target.value)} className="om-input font-mono tabular-nums text-xs" /></Field>
                </div>
                </details>

                <h3 className="text-sm font-semibold">{t('ui.access')}</h3>
                <div className="grid grid-cols-1 gap-3 sm:grid-cols-2">
                  <div className="flex items-center justify-between rounded-xl border border-border bg-muted/50 px-3.5 py-2.5">
                    <span className="body-5 text-ink">{t('settings.totpTitle')}</span>
                    <Switch checked={settings.twoFactorEnabled} onChange={(v) => v ? openTotp() : setConfirmation({ title: t('settings.totpTitle'), description: t('review.disable2FA'), action: t('review.disable'), run: () => updateSettings({ twoFactorEnabled: false }) })} label={t('settings.totpTitle')} />
                  </div>
                  <div className="flex items-center justify-between rounded-xl border border-border bg-muted/50 px-3.5 py-2.5">
                    <span className="body-5 text-ink">{t('settings.forceHttpsAccess')}</span>
                    <Switch checked={settings.forceHttps} onChange={(v) => updateSettings({ forceHttps: v })} label={t('settings.forceHttpsShort')} />
                  </div>
                </div>

                <div className="flex flex-wrap items-center justify-between gap-2">
                  {isSecurityDirty ? <span className="caption-5 text-warning">{t('settings.unsavedBar')}</span> : <span />}
                  <div className="om-settings-actions">
                    {isSecurityDirty && <Button variant="ghost" size="sm" onClick={() => { setAdminUser(settings.adminUsername); setNewPass(''); setWebPath(settings.webPath); setListenPort(String(settings.listenPort)); setIpWl(settings.loginIpWhitelist); setF2bT(String(settings.fail2banThreshold)); setF2bM(String(settings.fail2banBanMinutes)); }}>{t('settings.discardBtn')}</Button>}
                    <Button variant="primary" size="sm" type="submit" disabled={securitySaving || !isSecurityDirty || !adminUser.trim() || (newPass.length > 0 && newPass.length < 8)}>{t('settings.saveSecurityBtn')}</Button>
                  </div>
                </div>
              </form>
            </Card>

            <Card className="overflow-hidden">
              <div className="flex items-center justify-between border-b border-border px-4 py-2.5">
                <div className="flex items-center gap-2"><Key size={20} weight="duotone" className="text-accent" aria-hidden="true" /><span className="title-4 text-ink">{t('settings.apiKeysTitle')}</span></div>
                <Button variant="secondary" size="sm" onClick={() => { editor.setError(''); setFreshKey(null);setKeyName('');setKeyExpiry('');setKeyScope('read');setKeyOpen(true); }}><Plus size={14} aria-hidden="true" />{t('settings.newApiKeyBtn')}</Button>
              </div>
              <div tabIndex={0} role="region" aria-label={t('settings.apiKeysTitle')} className="om-table-wrapper">
                <table className="om-table om-table-stackable">
                  <thead>
                    <tr className="caption-4"><th>{t('settings.apiKeyName')}</th><th>{t('settings.apiKeyPrefix')}</th><th>{t('settings.apiKeyScope')}</th><th>{t('settings.apiKeyLastUsed')}</th><th className="text-right">{t('common.actions')}</th></tr>
                  </thead>
                  <tbody>
                    {apiKeys.map((k) => (
                      <tr key={k.id} className="hover:bg-hover/40">
                        <th><div className="flex gap-2 items-center"><Switch checked={!k.disabled && !(k.expiresAt && Date.parse(k.expiresAt)<=Date.now())} label={k.name} disabled={Boolean(k.expiresAt && Date.parse(k.expiresAt)<=Date.now())} onChange={v=>void setKeyDisabled(k.id,!v)}/><span className="body-5 text-ink">{k.name}</span></div>
                          {k.expiresAt&&<small className="text-ink-muted">{Date.parse(k.expiresAt)<=Date.now()?t('plus.expired'):new Date(Date.parse(k.expiresAt)-1).toLocaleDateString(undefined,{timeZone:settings.timezone})}</small>}</th>
                        <td data-label={t('settings.apiKeyPrefix')}><span className="font-mono caption-5 text-ink-secondary">{k.prefix}</span></td>
                        <td data-label={t('settings.apiKeyScope')}><Badge tone={k.scope === 'read-write' ? 'warning' : 'neutral'}>{t(k.scope === 'read-write' ? 'settings.apiKeyWriteDesc' : 'settings.apiKeyReadDesc')}</Badge></td>
                        <td data-label={t('settings.apiKeyLastUsed')}><span className="caption-5 text-ink-muted">{k.lastUsedAt || '—'}</span></td>
                        <td data-label={t('common.actions')} className="text-right"><Button variant="ghost" size="sm" onClick={() => setRevKey(k)} className="text-danger">{t('settings.revokeBtn')}</Button></td>
                      </tr>
                    ))}
                    {!apiKeys.length && <tr><td colSpan={5} className="py-8 text-center caption-3 text-ink-muted">{t('common.none')}</td></tr>}
                  </tbody>
                </table>
              </div>
            </Card>
          </div>
        )}

        {tab === 'security' && backendConnected && uninstallAvailable && (
          <Card className="flex flex-wrap items-center justify-between gap-3 border-danger/30 p-4">
            <div>
              <h2 className="body-4 text-ink">{t('settings.uninstallTitle')}</h2>
              <p className="caption-5 text-ink-secondary">{t('settings.uninstallDescription')}</p>
            </div>
            <Button variant="danger" size="sm" disabled={uninstallState === 'scheduled'} onClick={() => setUninstallOpen(true)}>
              <Trash size={14} aria-hidden="true" />{t('settings.uninstallTitle')}
            </Button>
          </Card>
        )}

        {tab === 'core' && (
          <div className="space-y-4">
            <Card className="overflow-hidden">
              <div className="flex flex-wrap items-center justify-between gap-3 border-b border-border px-4 py-3">
                <div className="flex flex-wrap items-center gap-3">
                  <span className="text-sm font-medium text-ink-secondary">{t('control.logLevel')}</span>
                  <Select
                    aria-label={t('control.logLevel')}
                    value={settings.logLevel}
                    onValueChange={(value) => updateSettings({ logLevel: value as PanelSettings['logLevel'] })}
                    className="w-24 py-1 font-mono text-xs"
                    options={['warn', 'info', 'debug', 'error'].map((value) => ({ value, label: value }))}
                  />
                  
                </div>
                <div className="om-settings-actions">
                  <Button variant="secondary" size="sm" onClick={() => { editor.setError(''); setRsOpen(true); }}><Plus size={14} aria-hidden="true" />{t('settings.addRuleSetBtn')}</Button>
                  <Button variant="primary" size="sm" disabled={updatingGeo || !ruleSets.length} onClick={async () => { setUpdatingGeo(true); await updateAllRuleSets(); setUpdatingGeo(false); }}>
                    <ArrowsClockwise size={14} aria-hidden="true" className={cn(updatingGeo && 'animate-spin')} />{updatingGeo ? t('settings.updatingGeoBtn') : t('plus.verifiedRules')}
                  </Button>
                </div>
              </div>
              <div tabIndex={0} role="region" aria-label="Rule-Set" className="om-table-wrapper">
                <table className="om-table om-table-stackable">
                  <thead>
                    <tr className="caption-4"><th>{t('review.rsName')}</th><th>{t('settings.rsColUrl')}</th><th>{t('settings.rsColCount')}</th><th>{t('settings.rsColUpdated')}</th><th className="text-right">{t('common.actions')}</th></tr>
                  </thead>
                  <tbody>
                    {ruleSets.map((rs) => (
                      <tr key={rs.id} className="hover:bg-hover/40">
                        <th><span className="font-mono body-5 text-ink">{rs.tag}</span></th>
                        <td data-label={t('settings.rsColUrl')}><span className="font-mono caption-5 text-ink-secondary block truncate max-w-80">{rs.url}</span></td>
                        <td data-label={t('settings.rsColCount')}><span className="font-mono tabular-nums caption-4 text-ink">{rs.verifiedAt && rs.ruleCount ? rs.ruleCount.toLocaleString() : '—'}</span></td>
                        <td data-label={t('settings.rsColUpdated')}><span className="font-mono caption-5 text-ink-muted">{rs.verifiedAt || t('plus.unverified')}</span></td>
                        <td data-label={t('common.delete')} className="text-right"><Button variant="ghost" size="icon" onClick={() => askDelete(rs.tag, () => deleteRuleSet(rs.id))} aria-label={`${t('common.delete')} ${rs.tag}`} className="h-8 w-8 text-ink-muted hover:text-danger"><Trash size={14} aria-hidden="true" /></Button></td>
                      </tr>
                    ))}
                    {!ruleSets.length && <tr><td colSpan={5} className="py-8 text-center caption-3 text-ink-muted">{t('common.none')}</td></tr>}
                  </tbody>
                </table>
              </div>
            </Card>

            <Card className="overflow-hidden">
              <div className="flex flex-wrap items-center justify-between gap-2 border-b border-border px-4 py-2.5">
                <span className="title-4 text-ink">{t('settings.liveJsonTitle')}</span>
                <div className="om-settings-actions om-json-actions">
                  {backendConnected && (
                    <Button variant="ghost" size="sm" id="json-refresh" disabled={loadingJson} onClick={() => setJsonRequest(n => n + 1)}>
                      <ArrowsClockwise size={14} aria-hidden="true" className={cn(loadingJson && 'animate-spin')} />{t('common.refresh')}
                    </Button>
                  )}
                  <Button variant="secondary" size="sm" id="json-download" disabled={!liveJson || loadingJson} onClick={() => downloadBlob(displayJson, 'application/json', `sing-box-config-${new Date().toISOString().slice(0, 10)}.json`)}><DownloadSimple size={14} aria-hidden="true" />{t('update.download')}</Button>
                  <Button variant="secondary" size="sm" id="json-copy" disabled={!liveJson || loadingJson} onClick={async () => { if (await copyFeedback(displayJson, t('toast.jsonCopied'))) { setCopiedJson(true); window.setTimeout(() => setCopiedJson(false), 1600); } }}>
                    {copiedJson ? <Check size={14} aria-hidden="true" /> : <Copy size={14} aria-hidden="true" />}{copiedJson ? t('common.copied') : t('common.copy')}
                  </Button>
                </div>
              </div>
              <div className="p-4">
                {loadingJson ? <div className="h-16 rounded-xl bg-muted animate-pulse" aria-busy="true" /> : liveJson ? (
                  <pre className="max-h-[46dvh] overflow-auto rounded-xl border border-border bg-muted p-4 font-mono text-xs leading-5 text-ink">
                    <code>{displayJson}</code>
                  </pre>
                ) : <p role="alert" className="text-sm text-danger">{t('review.configError')}</p>}
              </div>
            </Card>
          </div>
        )}

        {tab === 'backup' && (
          <div className="space-y-4">
            <Card className="divide-y divide-border overflow-hidden">
              <div className="flex flex-wrap items-center justify-between gap-3 px-4 py-3">
                <span className="body-5 text-ink">{t('settings.backupJsonTitle')}</span>
                <div className="om-settings-actions">
                  <input ref={fileRef} type="file" accept=".json,application/json" className="hidden" onChange={(e) => {
                    chooseBackup(e.target.files?.[0]);
                    e.target.value = '';
                  }} />
                  <Button variant="secondary" size="sm" disabled={!backendConnected || restoring} onClick={() => fileRef.current?.click()}><UploadSimple size={14} aria-hidden="true" />{t('settings.importRestoreBtn')}</Button>
                  <Button variant="primary" size="sm" disabled={!backendConnected} onClick={async () => {
                    try {
                      const snapshot = await apiClient.exportBackup();
                      const file = `${SHORT_NAME}-backup-${new Date().toISOString().slice(0, 10)}.json`;
                      downloadBlob(JSON.stringify(snapshot, null, 2), 'application/json;charset=utf-8', file);
                      pushToast({ tone: 'success', title: t('toast.backupExported', { file }) });
                    } catch (error) {
                      pushToast({ tone: 'danger', title: t('settings.exportBackupBtn'), detail: error instanceof Error ? error.message : undefined });
                    }
                  }}><DownloadSimple size={14} aria-hidden="true" />{t('settings.exportBackupBtn')}</Button>
                </div>
              </div>

              <div className="om-settings-switch-row">
                <span>{t('settings.autoBackupTitle')}</span>
                <Switch checked={settings.autoBackupEnabled} onChange={(v) => updateSettings({ autoBackupEnabled: v })} label={t('settings.autoBackupTitle')} />
                {settings.autoBackupEnabled && <div className="om-settings-actions">
                  <Select aria-label={t('settings.autoBackupTitle')} value={settings.autoBackupCron}
                    onValueChange={(value) => updateSettings({ autoBackupCron: value as 'daily' | 'weekly' })}
                    className="w-auto py-1 text-xs"
                    options={[{ value: 'daily', label: t('settings.backupDaily') }, { value: 'weekly', label: t('settings.backupWeekly') }]} />
                  <label className="inline-flex items-center gap-2 caption-4 text-ink-secondary cursor-pointer">
                    <input type="checkbox" checked={settings.autoBackupToTg} onChange={(e) => updateSettings({ autoBackupToTg: e.target.checked })} />{t('settings.backupPushTg')}
                  </label>
                </div>}
              </div>
              <div className="om-settings-switch-row">
                <span>{t('settings.meshTitle')}</span>
                <Switch checked={settings.privateMeshEnabled} onChange={(v) => updateSettings({ privateMeshEnabled: v })} label={t('settings.meshTitle')} />
                {settings.privateMeshEnabled && <div className="om-settings-actions">
                  <code className="text-xs text-ink-secondary [overflow-wrap:anywhere]">{showMesh ? settings.privateMeshToken : '••••••••'}</code>
                  <Button variant="ghost" size="sm" aria-pressed={showMesh} onClick={() => setShowMesh(!showMesh)}>{t(showMesh ? 'review.hide' : 'review.expand')}</Button>
                  <Button size="sm" disabled={!settings.privateMeshToken} onClick={() => void copyFeedback(settings.privateMeshToken)}><Copy size={14} />{t('common.copy')}</Button>
                  <Button variant="ghost" size="sm" onClick={() => setConfirmation({title:t('settings.meshTitle'), description:t('review.resetMesh'), action:t('common.reset'), run:() => updateSettings({ privateMeshToken: `om_mesh_live_${randomHex(8)}` })})}>{t('common.reset')}</Button>
                </div>}
              </div>
            </Card>

            <Card className="divide-y divide-border overflow-hidden">
              <div className="p-4 space-y-3">
                <div className="flex items-center justify-between">
                  <span className="body-5 text-ink">{t('settings.tgTitle')}</span>
                  <Switch checked={settings.telegramEnabled} onChange={(v) => updateSettings({ telegramEnabled: v })} label={t('settings.tgTitle')} />
                </div>
                <div className="grid grid-cols-1 gap-3 sm:grid-cols-3">
                  <input type="password" autoComplete="off" aria-label="Bot Token" value={tgToken} onChange={(e) => setTgToken(e.target.value)} placeholder="Bot Token" className="om-input font-mono text-xs" />
                  <input type="text" aria-label="Chat ID" value={tgChat} onChange={(e) => setTgChat(e.target.value)} placeholder="Chat ID" className="om-input font-mono text-xs" />
                  <input type="url" aria-label="Webhook URL" value={whUrl} onChange={(e) => setWhUrl(e.target.value)} placeholder={t('settings.tgWebhookPh')} className="om-input font-mono text-xs" />
                </div>
                <div className="flex flex-wrap items-center gap-3 pt-1">
                  {([['quotaAlert', t('settings.tgEvQuota')], ['certExpiry', t('settings.tgEvCert')], ['nodeCycleReset', t('settings.tgEvCycle')], ['loginAlert', t('settings.tgEvLogin')], ['partnerWebhook', t('settings.tgEvWebhook')]] as const).map(([k, label]) => (
                    <label key={k} className="inline-flex items-center gap-1.5 caption-4 text-ink-secondary cursor-pointer">
                      <input type="checkbox" checked={settings.tgEvents[k]} onChange={(e) => updateSettings({ tgEvents: { ...settings.tgEvents, [k]: e.target.checked } })} className="h-3.5 w-3.5" />{label}
                    </label>
                  ))}
                </div>
                <div className="flex flex-wrap items-center justify-between gap-2">
                  {isNotifyDirty ? <span className="caption-5 text-warning">{t('settings.unsavedBar')}</span> : <span />}
                  <div className="om-settings-actions">
                    {isNotifyDirty && <Button variant="ghost" size="sm" onClick={() => { setTgToken(settings.telegramBotToken); setTgChat(settings.telegramChatId); setWhUrl(settings.webhookUrl); }}>{t('settings.discardBtn')}</Button>}
                    <Button variant="secondary" size="sm" onClick={() => void sendTestAlert({ telegramEnabled: settings.telegramEnabled, telegramBotToken: tgToken.trim(), telegramChatId: tgChat.trim(), webhookUrl: whUrl.trim() })}>{t('settings.sendTestBtn')}</Button>
                    <Button variant="primary" size="sm" disabled={!isNotifyDirty} onClick={() => updateSettings({ telegramBotToken: tgToken.trim(), telegramChatId: tgChat.trim(), webhookUrl: whUrl.trim() })}>{t('settings.saveNotifyBtn')}</Button>
                  </div>
                </div>
              </div>
            </Card>

          </div>
        )}

        {tab === 'audit' && (
            <Card className="overflow-hidden">
              <div tabIndex={0} role="region" aria-label={t('settings.navAudit')} className="om-table-wrapper">
                <table className="om-table om-table-stackable">
                  <thead>
                    <tr className="caption-4"><th>{t('settings.auditColTime')}</th><th>{t('settings.auditColActor')}</th><th>{t('settings.auditColAction')}</th><th>{t('settings.auditColTarget')}</th><th className="text-right">{t('settings.auditColResult')}</th></tr>
                  </thead>
                  <tbody>
                    {auditLogs.map((a) => (
                      <tr key={a.id} className="hover:bg-hover/40">
                        <th><span className="font-mono caption-5 text-ink-muted">{a.time}</span></th>
                        <td data-label={t('settings.auditColActor')}><span className="body-5 text-ink">{a.actor}</span><span className="font-mono caption-5 text-ink-muted ml-2">{a.ip}</span></td>
                        <td data-label={t('settings.auditColAction')}><span className="caption-4 text-ink">{a.action}</span></td>
                        <td data-label={t('settings.auditColTarget')}><span className="font-mono caption-5 text-ink-secondary">{a.target}</span></td>
                        <td data-label={t('settings.auditColResult')} className="text-right"><Badge tone={a.result === 'ok' ? 'success' : 'danger'}>{a.result === 'ok' ? t('settings.auditOk') : t('settings.auditDenied')}</Badge></td>
                      </tr>
                    ))}
                    {!auditLogs.length && <tr><td colSpan={5} className="py-8 text-center caption-2 text-ink-muted">{t('settings.auditEmpty')}</td></tr>}
                  </tbody>
                </table>
              </div>
            </Card>
        )}

        <NativeModal open={certOpen} dismissible={!issuingCert} onClose={closeCertificate} title={t('settings.certModalTitle')} size="md" footer={
          <>
            {certError && <p role="alert" className="mr-auto min-w-0 text-sm text-danger">{certError}</p>}
            <Button variant="secondary" disabled={issuingCert} onClick={closeCertificate}>{t('common.cancel')}</Button>
            <Button variant="primary" type="submit" form="issue-cert-form" disabled={issuingCert || !certDomain.trim() || (certMode === 'manual' && (!certPem.trim() || !certKey.trim()))}>
              {certMode === 'acme' ? t('settings.certSubmitAcme') : certMode === 'manual' ? t('settings.certSubmitManual') : t('settings.certSubmitSelf')}
            </Button>
          </>
        }>
          <form id="issue-cert-form" className="space-y-4" onChange={() => setCertError('')} onSubmit={async (e) => {
            e.preventDefault();
            if (!certDomain.trim() || issuingCert) return;
            setIssuingCert(true);
            try {
              setCertError('');
              await issueCertificate({
                domain: certDomain.trim(), method: certMode === 'acme' ? certAcme : certMode,
                dnsProvider: certMode === 'acme' && certAcme === 'acme-dns' ? 'cloudflare' : undefined,
                dnsApiToken: certMode === 'acme' && certAcme === 'acme-dns' && certToken.trim() ? certToken.trim() : undefined,
                ca: certMode === 'acme' ? "Let's Encrypt" : certMode === 'manual' ? 'Custom' : 'Self-Signed',
                keyType: certKeyType, ...(certMode === 'manual' ? { manualCert: certPem.trim(), manualKey: certKey.trim() } : {}),
              });
              closeCertificate();
            } catch (error) {
              setCertError(error instanceof ApiError ? error.message : t('ux.offline'));
            } finally { setIssuingCert(false); }
          }}>
            <div className="om-cert-modes grid grid-cols-3 gap-1 rounded-xl border border-border bg-muted p-1">
              {([['acme', t('review.certAuto')], ['manual', t('review.certManual')], ['self-signed', t('review.certSelf')]] as const).map(([id, label]) => (
                <button key={id} type="button" disabled={issuingCert} aria-pressed={certMode === id} onClick={() => { setCertMode(id); setCertError(''); }} className={cn('rounded-lg py-1.5 caption-4', certMode === id ? 'bg-surface text-ink shadow-xs' : 'text-ink-secondary hover:text-ink')}>{label}</button>
              ))}
            </div>
            <div className="grid grid-cols-1 gap-3 sm:grid-cols-3">
              <Field id="c-domain" label={t('settings.certDomainLabel')} className={certMode === 'manual' ? 'sm:col-span-3' : 'sm:col-span-2'}>
                <input id="c-domain" type="text" required autoFocus placeholder={t('settings.certDomainPh')} value={certDomain} onChange={(e) => setCertDomain(e.target.value)} className="om-input font-mono text-xs" />
              </Field>
              {certMode !== 'manual' && <Field id="c-keytype" label={t('settings.certKeyType')}>
                <Select
                  id="c-keytype"
                  value={certKeyType}
                  onValueChange={(value) => setCertKeyType(value as 'EC-256' | 'RSA-2048')}
                  className="font-mono text-xs"
                  options={[
                    { value: 'EC-256', label: t('settings.certKeyEc') },
                    { value: 'RSA-2048', label: 'RSA-2048' },
                  ]}
                />
              </Field>}
            </div>
            {certMode === 'acme' && (
              <div className="space-y-3">
                <div className="grid grid-cols-1 sm:grid-cols-2 gap-3">
                  <Field id="c-ca" label={t('settings.certCaLabel')}>
                    <input id="c-ca" readOnly className="om-input text-sm" value="Let's Encrypt" />
                  </Field>
                  <Field id="c-acme" label={t('settings.certChallengeLabel')}>
                    <Select
                      id="c-acme"
                      value={certAcme}
                      onValueChange={(value) => { setCertError(''); setCertAcme(value as 'acme-dns' | 'acme-http'); }}
                      className="text-xs"
                      options={[
                        { value: 'acme-dns', label: t('settings.certChallengeDns') },
                        { value: 'acme-http', label: t('settings.certChallengeHttp') },
                      ]}
                    />
                  </Field>
                </div>
                <p className="text-xs text-ink-secondary break-words">{t(certAcme === 'acme-dns' ? 'plus.dnsHint' : 'plus.httpHint')}</p>
                {certAcme === 'acme-dns' && (
                  <div className="grid grid-cols-1 sm:grid-cols-2 gap-3">
                    <Field id="c-dns" label={t('settings.certDnsProvider')}>
                      <input id="c-dns" readOnly className="om-input text-sm" value="Cloudflare" />
                    </Field>
                    <Field id="c-token" label="DNS API Token">
                      <input id="c-token" type="password" placeholder="API Token / AccessKey" value={certToken} onChange={(e) => setCertToken(e.target.value)} className="om-input font-mono text-xs" />
                    </Field>
                  </div>
                )}
              </div>
            )}
            {certMode === 'manual' && (
              <div className="space-y-3">
                <textarea rows={3} required aria-label="fullchain.pem" spellCheck={false} placeholder="-----BEGIN CERTIFICATE----- (fullchain.pem)" value={certPem} onChange={(e) => setCertPem(e.target.value)} className="om-input font-mono text-xs" />
                <textarea rows={3} required aria-label="privkey.pem" spellCheck={false} autoComplete="off" placeholder="-----BEGIN PRIVATE KEY----- (privkey.pem)" value={certKey} onChange={(e) => setCertKey(e.target.value)} className="om-input font-mono text-xs" />
              </div>
            )}
          </form>
        </NativeModal>

        <NativeModal open={Boolean(inspectCert)} onClose={() => setInspectCert(null)} title={inspectCert ? t('settings.certPathTitle', { domain: inspectCert.domain }) : ''} size="sm" footer={<Button variant="primary" onClick={() => setInspectCert(null)}>{t('common.close')}</Button>}>
          {inspectCert && (
            <div className="space-y-2 font-mono text-xs">
              {([['certificate_path', inspectCert.certPath], ['key_path', inspectCert.keyPath]] as const).map(([k, v]) => (
                <div key={k} className="rounded-lg border border-border bg-muted p-2.5">
                  <div className="flex items-center justify-between mb-1">
                    <span className="text-ink-muted">{k}</span>
                    <button type="button" onClick={() => void copyFeedback(v)} aria-label={`Copy ${k}`} className="rounded p-0.5 text-ink-muted hover:text-ink"><Copy size={13} aria-hidden="true" /></button>
                  </div>
                  <div className="text-ink break-all">{v}</div>
                </div>
              ))}
            </div>
          )}
        </NativeModal>

        <NativeModal open={totpOpen} dismissible={!securitySaving} onClose={() => setTotpOpen(false)} title={t('settings.totpModalTitle')} size="sm" footer={<>
          <Button variant="secondary" disabled={securitySaving} onClick={() => setTotpOpen(false)}>{t('common.cancel')}</Button>
          <Button variant="primary" disabled={!settings.twoFactorSecret || securitySaving || totpCode.length !== 6} onClick={async () => {
            setSecuritySaving(true);
            if (await updateSettings({ twoFactorEnabled: true, totpCode })) { setTotpCode(''); setTotpOpen(false); }
            else setTotpError(true);
            setSecuritySaving(false);
          }}>{t('common.enable')} {t('settings.totpTitle')}</Button>
        </>}>
          <div className="space-y-3">
            <div className="flex flex-col items-center rounded-xl border border-border bg-white p-4"><QRCodeSVG value={totpUri} size={172} level="M" /></div>
            <div className="flex items-center justify-between gap-2 rounded-lg border border-border bg-muted px-3 py-2 font-mono text-xs">
              <span className="truncate">{settings.twoFactorSecret}</span>
              <div className="flex items-center gap-1.5 shrink-0">
                <button type="button" onClick={() => void copyFeedback(settings.twoFactorSecret)} aria-label={t('common.copy')} className="rounded p-0.5 text-ink-muted hover:text-ink"><Copy size={14} aria-hidden="true" /></button>
                <ShieldCheck size={16} className="text-success" aria-hidden="true" />
              </div>
            </div>
            <Field id="totp-code" label={t('login.totp')}>
              <input id="totp-code" autoComplete="one-time-code" inputMode="numeric" maxLength={6} placeholder={t('login.totpPh')} value={totpCode} onChange={(e) => { setTotpError(false); setTotpCode(e.target.value.replace(/[^0-9]/g, '')); }} className="om-input font-mono" />
              {totpError && <p role="alert" className="text-sm text-danger">{t('ux.badCode')}</p>}
            </Field>
          </div>
        </NativeModal>

        <NativeModal open={dnsOpen} dismissible={!editor.saving} onClose={() => setDnsOpen(false)} title={t('settings.dnsModalTitle')} size="sm" footer={<> {editor.error && <p role="alert" className="mr-auto min-w-0 break-words text-sm text-danger">{editor.error}</p>}<Button disabled={editor.saving} variant="secondary" onClick={() => setDnsOpen(false)}>{t('common.cancel')}</Button><Button disabled={editor.saving || !dnsTag.trim() || !dnsAddr.trim()} variant="primary" type="submit" form="add-dns-form">{t('common.add')}</Button></>}>
          <form id="add-dns-form" className="space-y-3" onChange={() => editor.setError('')} onSubmit={(e) => {
            e.preventDefault();
            if (!dnsTag.trim() || !dnsAddr.trim()) return;
            void editor.submit(() => addDnsUpstream({ tag: dnsTag.trim(), address: dnsAddr.trim(), detour: dnsDetour, strategy: settings.dnsStrategy, enabled: true }), () => { setDnsTag(''); setDnsOpen(false); });
          }}>
            <Field id="dns-name" label={t('review.dnsName')}><input id="dns-name" type="text" required autoFocus placeholder="dns-quad9" value={dnsTag} onChange={(e) => setDnsTag(e.target.value)} className="om-input font-mono text-xs" /></Field>
            <Field id="dns-address" label={t('settings.dnsColServer')}><input id="dns-address" type="text" required placeholder="https://9.9.9.9/dns-query" value={dnsAddr} onChange={(e) => setDnsAddr(e.target.value)} className="om-input font-mono text-xs" /></Field>
            <Field id="dns-exit" label={t('nav.outbounds')}>
            <Select id="dns-exit"
              aria-label={t('nav.outbounds')}
              value={dnsDetour}
              onValueChange={setDnsDetour}
              className="font-mono text-xs"
              options={outbounds
                .filter((o) => o.kind !== 'block')
                .map((o) => ({ value: o.tag, label: o.tag === 'direct' ? t('detail.direct') : o.name || o.tag }))}
            />
            </Field>
          </form>
        </NativeModal>

        <NativeModal open={keyOpen} dismissible={!editor.saving} onClose={() => { setKeyOpen(false); setFreshKey(null); }} title={t('settings.apiKeyModalTitle')} size="sm" footer={
          freshKey ? (
            <Button variant="primary" onClick={async () => { if (await copyFeedback(freshKey, t('toast.apiKeyCopied'))) setKeyOpen(false); else editor.setError(t('common.copyFailed')); }}>{t('settings.apiKeyCopyClose')}</Button>
          ) : (
            <>{editor.error && <p role="alert" className="mr-auto min-w-0 break-words text-sm text-danger">{editor.error}</p>}<Button variant="secondary" disabled={editor.saving} onClick={() => setKeyOpen(false)}>{t('common.cancel')}</Button><Button variant="primary" disabled={editor.saving || !keyName.trim()} type="submit" form="add-apikey-form">{t('settings.apiKeyGenBtn')}</Button></>
          )
        }>
          {freshKey ? (
            <div className="space-y-2">
              <div className="caption-4 text-warning">{t('settings.apiKeyOnceWarn')}</div>
              {editor.error && <p role="alert" className="mr-auto min-w-0 break-words text-sm text-danger">{editor.error}</p>}
              <div className="rounded-lg border border-border bg-muted p-3 font-mono text-xs break-all text-ink">{freshKey}</div>
            </div>
          ) : (
            <form id="add-apikey-form" className="space-y-3" onChange={() => editor.setError('')} onSubmit={async (e) => {
              e.preventDefault();
              if (!keyName.trim()) return;
              void editor.submit(() => createApiKey(keyName, keyScope,keyExpiry), () => setKeyName(''), setFreshKey);
            }}>
              <Field id="key-name" label={t('settings.apiKeyName')}><input id="key-name" type="text" required autoFocus placeholder={t('settings.apiKeyNamePh')} value={keyName} onChange={(e) => setKeyName(e.target.value)} className="om-input" /></Field>
              <Field id="key-expiry" label={t('plus.expires')}><DatePicker id="key-expiry" label={t('plus.expires')} value={keyExpiry} onChange={setKeyExpiry}/></Field>
              <Field id="key-scope" label={t('settings.apiKeyScope')}>
              <Select id="key-scope"
                aria-label={t('settings.apiKeyScope')}
                value={keyScope}
                onValueChange={(value) => setKeyScope(value as AdminApiKey['scope'])}
                options={[
                  { value: 'read-write', label: t('settings.apiKeyWriteDesc') },
                  { value: 'read', label: t('settings.apiKeyReadDesc') },
                ]}
              />
              </Field>
            </form>
          )}
        </NativeModal>

        <NativeModal open={rsOpen} dismissible={!editor.saving} onClose={() => setRsOpen(false)} title={t('settings.rsModalTitle')} size="sm" footer={<> {editor.error && <p role="alert" className="mr-auto min-w-0 break-words text-sm text-danger">{editor.error}</p>}<Button disabled={editor.saving} variant="secondary" onClick={() => setRsOpen(false)}>{t('common.cancel')}</Button><Button disabled={editor.saving || !rsTag.trim() || !rsUrl.trim()} variant="primary" type="submit" form="add-rs-form">{t('common.add')}</Button></>}>
          <form id="add-rs-form" className="space-y-3" onChange={() => editor.setError('')} onSubmit={(e) => {
            e.preventDefault();
            if (!rsTag.trim() || !rsUrl.trim()) return;
            void editor.submit(() => addRuleSet({ tag: rsTag.trim(), format: 'binary', url: rsUrl.trim() }), () => { setRsTag(''); setRsUrl(''); setRsOpen(false); });
          }}>
            <Field id="rs-name" label={t('review.rsName')}><input id="rs-name" type="text" required autoFocus placeholder="geosite-disney" value={rsTag} onChange={(e) => setRsTag(e.target.value)} className="om-input font-mono text-xs" /></Field>
            <Field id="rs-url" label={t('settings.rsColUrl')}><input id="rs-url" type="url" required placeholder="https://…/geosite-disney.srs" value={rsUrl} onChange={(e) => setRsUrl(e.target.value)} className="om-input font-mono text-xs" /></Field>
          </form>
        </NativeModal>

        <NativeModal
          open={uninstallOpen} onClose={closeUninstall} size="sm"
          title={t('settings.uninstallTitle')} dismissible={uninstallState !== 'sending'}
          closeLabel={t('common.close')}
          footer={uninstallState === 'scheduled' ? undefined : (
            <>
              <Button variant="secondary" disabled={uninstallState === 'sending'} onClick={closeUninstall}>{t('common.cancel')}</Button>
              <Button variant="danger" type="submit" form="uninstall-panel-form" disabled={!canUninstall}>{t('settings.uninstallTitle')}</Button>
            </>
          )}
        >
          {uninstallState === 'scheduled' ? (
            <p role="status" className="body-5 text-ink">{t('settings.uninstallScheduled')}</p>
          ) : (
            <form id="uninstall-panel-form" className="space-y-4" onSubmit={confirmUninstall}>
              <p className="body-5 text-ink">{t('settings.uninstallDescription')}</p>
              <label className="flex items-center gap-2 body-5 text-ink">
                <input type="checkbox" id="uninstall-purge" checked={uninstallPurge}
                  onChange={(e) => { setUninstallPurge(e.target.checked); setUninstallErase(''); setUninstallError(''); }}
                  disabled={uninstallState === 'sending'} />
                {t('settings.uninstallPurge')}
              </label>
              {uninstallPurge && (
                <Field id="uninstall-erase" label={t('settings.uninstallErase')}>
                  <input id="uninstall-erase" className="om-input" autoComplete="off" placeholder="DELETE"
                    value={uninstallErase} onChange={(e) => setUninstallErase(e.target.value)} disabled={uninstallState === 'sending'} />
                </Field>
              )}
              {uninstallError && <p role="alert" className="caption-4 text-danger">{uninstallError}</p>}
            </form>
          )}
        </NativeModal>

        <ConfirmDialog open={!!confirmation} onClose={() => setConfirmation(null)}
          title={confirmation?.title ?? ''} description={confirmation?.description ?? ''}
          cancelLabel={t('common.cancel')} confirmLabel={confirmation?.action ?? ''}
          onConfirm={() => { void confirmation?.run(); }} />
        <ConfirmDialog open={Boolean(delCert)} onClose={() => setDelCert(null)} onConfirm={() => delCert && deleteCertificate(delCert.id)} title={t('settings.certDeleteTitle')} description={t('settings.certDeleteDesc', { domain: delCert?.domain ?? '' })} cancelLabel={t('common.cancel')} confirmLabel={t('common.confirmDelete')} />
        <ConfirmDialog open={Boolean(revKey)} onClose={() => setRevKey(null)} onConfirm={() => revKey && revokeApiKey(revKey.id)} title={t('settings.keyRevokeTitle')} description={t('settings.keyRevokeDesc', { name: revKey?.name ?? '' })} cancelLabel={t('common.cancel')} confirmLabel={t('settings.revokeBtn')} />
        <ConfirmDialog open={clearAuditOpen} onClose={() => setClearAuditOpen(false)} onConfirm={() => clearAuditLogs()} title={t('settings.auditClearTitle')} description={t('settings.auditClearDesc')} cancelLabel={t('common.cancel')} confirmLabel={t('settings.clearAuditBtn')} />
    </PageTabs>
  );
}
