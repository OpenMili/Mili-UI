import { useState, type FormEvent } from 'react';
import { Link } from 'react-router-dom';
import { ArrowRight, WarningCircle } from '@phosphor-icons/react';
import { usePanel } from '@/context/PanelContext';
import { Button, Field, NativeModal, Switch } from '@/components/ui/primitives';
import { Select } from '@/components/ui/Select';
import { SelectAll, toggleItems } from './SelectAll';
import { TargetPicker } from './TargetPicker';
import { TargetSummary } from './TargetSummary';
import { ExitPicker, useExitChoice } from './ExitPicker';
import { PresetOptions, sameRule, type RulePreset } from '@/components/ui/RuleLibrary';
import { useEditorSave } from '@/lib/useEditorSave';
import type { RoutingRule, RoutingTier } from '@/types/panel';
import { matchKeys, scopeKeys, useRouteLabels, type Draft } from './labels';

type Kind = RoutingRule['matchType'];
const examples: Record<Kind, string> = {
  domain_suffix: 'example.com, docs.example.org',
  ip_cidr: '192.0.2.1, 198.51.100.0/24, 2001:db8::/32',
  port: '80, 443, 8443',
  geosite: 'category-ads-all',
  geoip: 'cn, jp',
  final: '',
};
const split = (value: string) => [
  ...new Set(
    value
      .trim()
      .split(/[,，;；\s]+/)
      .filter(Boolean),
  ),
];
export type EditorState = { rule?: RoutingRule; presets?: RulePreset[]; tier: RoutingTier; ids: string[] };

export function RuleEditor({
  initial,
  back,
  close,
  saved,
  edit,
}: {
  initial: EditorState;
  back?: () => void;
  close: () => void;
  saved: () => void;
  edit: (rule: RoutingRule) => void;
}) {
  const { nodes, subscriptions, saveRule, batchRules, rules, t, pushToast } = usePanel();
  const labels = useRouteLabels();
  const { rule, presets = [] } = initial;
  const multiple = presets.length > 1;
  const preset = presets.length === 1 ? presets[0] : undefined;
  const editor = useEditorSave();
  const [tier, setTier] = useState(initial.tier);
  const [targets, setTargets] = useState<Partial<Record<RoutingTier, string[]>>>({ [tier]: initial.ids });
  const [search, setSearch] = useState('');
  const [name, setName] = useState(rule ? labels.name(rule) : (preset?.title ?? ''));
  const [enabled, setEnabled] = useState(rule?.enabled ?? !presets.length);
  const [kind, setKind] = useState<Kind>(rule?.matchType ?? preset?.matchType ?? 'domain_suffix');
  const [expanded, setExpanded] = useState(false);
  const [values, setValues] = useState<Partial<Record<Kind, string>>>({
    [kind]: (rule?.matchValues ?? preset?.values ?? []).join('\n'),
  });
  const [ports, setPorts] = useState(initial.tier === 'port' ? initial.ids.join(', ') : '');
  const choice = useExitChoice(
    multiple ? '' : (rule?.outboundTag ?? preset?.outbound ?? 'direct'),
    rule?.outboundTags,
  );
  const { out } = choice;
  const items =
    tier === 'subscription'
      ? subscriptions.map((s) => ({ id: s.id, label: s.name }))
      : nodes.map((n) => ({
          id: tier === 'port' ? String(n.port) : n.id,
          label: tier === 'port' ? ':' + n.port + ' · ' + n.remark : n.remark + ' · :' + n.port,
        }));
  const choices = [...new Map(items.map((i) => [i.id, i])).values()];
  const selected = tier === 'global' ? [] : tier === 'port' ? split(ports) : (targets[tier] ?? []);
  const invalidPort = (v: string) => !/^\d+$/.test(v) || Number(v) < 1 || Number(v) > 65535;
  const badPort = tier === 'port' && selected.some(invalidPort);
  const validIds = new Set(items.map((i) => i.id));
  const missing = selected.filter((id) => !validIds.has(id));
  const visible = [
    ...choices,
    ...(tier === 'port' ? [] : missing.map((id) => ({ id, label: id + ' · ' + t('routing.unbound') }))),
  ].filter((item) => item.label.toLowerCase().includes(search.trim().toLowerCase()));
  function changeSelected(next: string[]) {
    if (tier === 'port') setPorts(next.join(', '));
    else setTargets({ ...targets, [tier]: next });
    editor.setError('');
  }
  const raw = values[kind] ?? '';
  const normalized =
    kind === 'final'
      ? ['*']
      : split(raw).map((v) => {
          if (kind === 'port' && !invalidPort(v)) return String(Number(v));
          if (kind !== 'domain_suffix') return v;
          if (/^https?:\/\//i.test(v)) {
            try {
              const url = new URL(v);
              if (!url.username && !url.password) return url.hostname.toLowerCase().replace(/\.$/, '');
            } catch {
              /* Validation below handles malformed URLs. */
            }
          }
          return v
            .toLowerCase()
            .replace(/^\*?\./, '')
            .replace(/\.$/, '');
        });
  const parsed = [...new Set(normalized)];
  const issue =
    kind === 'port'
      ? parsed.some(invalidPort)
      : kind === 'domain_suffix' && parsed.some((v) => !v || /[\/:@?#]/.test(v));
  // Never hide the typing surface while entering the first value or fixing an error.
  const keepOpen = !parsed.length || issue || !!editor.error;
  const showValues = expanded || keepOpen;
  const existing = multiple
    ? undefined
    : sameRule(
        rules.filter((r) => r.id !== rule?.id),
        { tier, targetIds: selected, matchType: kind, matchValues: parsed },
      );
  const shadow = rules.some(
    (r) =>
      r.id !== rule?.id &&
      r.enabled &&
      r.tier === 'global' &&
      r.matchType === 'final' &&
      (!rule || r.priority < rule.priority),
  );
  const rows = multiple
    ? presets.map((item) => {
        const draft: Draft = {
          name: item.title,
          enabled,
          tier,
          targetIds: selected,
          matchType: item.matchType,
          matchValues: item.values,
          ...choice.payload,
          outboundTag: choice.multi ? '' : out || item.outbound,
        };
        return { item, draft, duplicate: sameRule(rules, draft) };
      })
    : [];
  const pending = rows.filter((row) => !row.duplicate).map((row) => row.draft);
  const outOptions = multiple
    ? [{ value: '', label: t('route.keepDefault') }, ...labels.options]
    : labels.options;
  const outValid = choice.valid || (!choice.multi && multiple && !out);
  const canSave =
    !editor.saving &&
    !existing &&
    !issue &&
    outValid &&
    (multiple ? pending.length > 0 : parsed.length > 0) &&
    !badPort &&
    (tier === 'global' || (selected.length > 0 && (tier === 'port' || !missing.length)));
  const from = labels.source({ tier, targetIds: selected });
  const destination =
    kind === 'final' ? t('route.destAll') : issue ? labels.match(kind) : parsed[0] || labels.match(kind);
  const autoName = (destination + ' → ' + choice.label).slice(0, 100);
  function save(e: FormEvent) {
    e.preventDefault();
    if (!canSave) return;
    if (multiple) {
      void editor.submit(
        () => batchRules({ action: 'create', rules: pending }),
        close,
        (result) => {
          const skipped = rows.length - pending.length + result.skipped;
          pushToast({
            tone: 'success',
            title: t('route.addedCount', { count: result.changed }),
            detail: [
              skipped ? t('route.skippedCount', { count: skipped }) : '',
              result.changed && !enabled ? t('plus.savedOff') : '',
            ]
              .filter(Boolean)
              .join(' · '),
          });
          saved();
        },
      );
      return;
    }
    const draft: Draft = {
      name: name.trim() || autoName,
      enabled,
      tier,
      targetIds: selected,
      matchType: kind,
      matchValues: parsed,
      ...choice.payload,
    };
    void editor.submit(
      () => saveRule(rule?.id ?? null, draft),
      close,
      () => {
        if (!enabled && !rule) pushToast({ tone: 'success', title: t('plus.savedOff'), detail: draft.name });
        saved();
      },
    );
  }
  const problem =
    multiple && editor.error
      ? t('route.inactiveExit')
      : editor.error.match(/invalid (IP|website|rule set|destination port)/)
        ? t('route.invalid')
        : editor.error;
  return (
    <NativeModal
      open
      onClose={close}
      dismissible={!editor.saving}
      title={multiple ? t('route.multiple') : t(rule ? 'routing.editRuleTitle' : 'routing.addRule')}
      size="md"
      closeLabel={t('modal.close')}
      footer={
        <>
          {problem && (
            <p className="mr-auto text-sm text-danger break-words" role="alert">
              {problem}
            </p>
          )}
          <Button onClick={back ?? close} disabled={editor.saving}>
            {t(back ? 'route.back' : 'common.cancel')}
          </Button>
          <Button variant="primary" type="submit" form="add-routing-rule-form" disabled={!canSave}>
            {multiple
              ? t('route.addCount', { count: pending.length })
              : t(rule ? 'common.save' : preset ? 'plus.savePreset' : 'routing.addRule')}
          </Button>
        </>
      }
    >
      <form
        id="add-routing-rule-form"
        className="om-route-form"
        onSubmit={save}
        onChange={() => editor.setError('')}
      >
        {preset && <PresetOptions item={preset} enabled={enabled} change={setEnabled} />}
        {multiple && (
          <div className="om-preset-review">
            <span>
              <strong>{t('nodes.batchSelected', { count: rows.length })}</strong>
              <small>{t('route.presetReview')}</small>
            </span>
            <div>
              <span>{t('plus.enablePreset')}</span>
              <Switch checked={enabled} label={t('plus.enablePreset')} onChange={setEnabled} />
            </div>
          </div>
        )}
        <div className="om-rule-step">
          <label htmlFor="r-tier">
            <b>1</b>
            {t('route.source')}
            {tier !== 'global' && <small>{t('route.sourcePick')}</small>}
          </label>
          <Select
            id="r-tier"
            value={tier}
            onValueChange={(v) => {
              setTier(v as RoutingTier);
              setSearch('');
              editor.setError('');
            }}
            options={(Object.keys(scopeKeys) as RoutingTier[]).map((value) => ({
              value,
              label: labels.scope(value),
            }))}
          />
          {tier !== 'global' && (
            <>
              {tier === 'port' && (
                <>
                  <input
                    id="r-source-port"
                    type="text"
                    className="om-input"
                    aria-label={t('route.sourcePort')}
                    placeholder="443, 8443"
                    value={ports}
                    onChange={(e) => setPorts(e.target.value)}
                  />
                  <small>
                    {t(badPort ? 'route.badPort' : missing.length ? 'route.pendingPort' : 'route.portHint')}
                  </small>
                </>
              )}
              {(choices.length > 1 || selected.length > 0) && (
                <div className="om-source-tools">
                  <span>{t('nodes.batchSelected', { count: selected.length })}</span>
                  {choices.length > 1 && (
                    <SelectAll
                      visible={visible.filter((item) => validIds.has(item.id)).map((item) => item.id)}
                      selected={selected}
                      onChange={changeSelected}
                    />
                  )}
                  <button type="button" disabled={!selected.length} onClick={() => changeSelected([])}>
                    {t('subs.clearAll')}
                  </button>
                </div>
              )}
              {choices.length > 5 && (
                <input
                  type="search"
                  value={search}
                  onChange={(e) => setSearch(e.target.value)}
                  aria-label={t('route.lookup')}
                  placeholder={t('route.lookup')}
                  className="om-input"
                />
              )}
              {!!visible.length && (
                <div className="om-route-choices">
                  {visible.map((item) => (
                    <label key={item.id}>
                      <input
                        type="checkbox"
                        checked={selected.includes(item.id)}
                        onChange={(e) => changeSelected(toggleItems(selected, [item.id], e.target.checked))}
                      />
                      <span>{item.label}</span>
                    </label>
                  ))}
                </div>
              )}
              {!choices.length && tier !== 'port' ? (
                <Link
                  className="text-accent text-sm inline-flex items-center gap-1"
                  to={tier === 'subscription' ? '/subscriptions?action=new' : '/nodes?action=new'}
                >
                  {t(tier === 'subscription' ? 'subs.modalCreateTitle' : 'nodes.create')}
                  <ArrowRight size={14} />
                </Link>
              ) : search && !visible.length ? (
                <small>{t('detail.noMatches')}</small>
              ) : null}
              {tier !== 'port' && missing.length > 0 && (
                <small className="text-warning">{t('ux.needTarget')}</small>
              )}
            </>
          )}
        </div>
        <div className="om-rule-step">
          {multiple ? (
            <>
              <label>
                <b>2</b>
                {t('route.dest')}
              </label>
              <TargetSummary
                batch
                count={rows.length}
                preview={rows.map((r) => r.item.title).join(' · ')}
                expanded={expanded}
                toggle={() => setExpanded(!expanded)}
              />
              <ul id="batch-targets" hidden={!expanded} className="om-rule-batch-list om-batch-presets">
                {rows.map(({ item, draft, duplicate }) => (
                  <li key={item.id} data-duplicate={!!duplicate}>
                    <div>
                      <strong>{item.title}</strong>
                      <small>
                        {labels.match(item.matchType)} · {item.values.length}
                      </small>
                    </div>
                    <span>{duplicate ? t('route.skip') : labels.ruleExit(draft)}</span>
                  </li>
                ))}
              </ul>
              {rows.length !== pending.length && (
                <small role="status">
                  {t('route.skippedCount', { count: rows.length - pending.length })}
                </small>
              )}
            </>
          ) : (
            <>
              <div className="om-target-heading">
                <label htmlFor="r-match-type">
                  <b>2</b>
                  {t('route.dest')}
                </label>
                {(kind === 'domain_suffix' || kind === 'port' || kind === 'ip_cidr') && (
                  <TargetPicker
                    key={kind}
                    kind={kind}
                    values={parsed}
                    append={(extra) => {
                      setValues({ ...values, [kind]: [...split(raw), ...extra].join('\n') });
                      setExpanded(false);
                      editor.setError('');
                    }}
                  />
                )}
              </div>
              <Select
                id="r-match-type"
                value={kind}
                options={(Object.keys(matchKeys) as Kind[]).map((value) => ({
                  value,
                  label: labels.match(value),
                }))}
                onValueChange={(v) => {
                  setKind(v as Kind);
                  setExpanded(false);
                  editor.setError('');
                }}
              />
              {kind !== 'final' && (
                <>
                  <TargetSummary
                    count={parsed.length}
                    preview={parsed[0]}
                    expanded={showValues}
                    disabled={keepOpen}
                    toggle={() => setExpanded(!expanded)}
                  />
                  <textarea
                    id="r-vals"
                    hidden={!showValues}
                    rows={Math.max(3, Math.min(10, raw.split('\n').length))}
                    aria-label={t('routing.matchVals')}
                    placeholder={examples[kind]}
                    value={raw}
                    onChange={(e) => {
                      setExpanded(true);
                      setValues({ ...values, [kind]: e.target.value });
                    }}
                    className="om-input"
                    required
                    spellCheck={false}
                  />
                  {showValues && (
                    <small className={issue ? 'text-warning' : undefined}>
                      {issue ? t(kind === 'port' ? 'route.badPort' : 'route.invalid') : t('route.values')}
                    </small>
                  )}
                </>
              )}
            </>
          )}
        </div>
        <div className="om-rule-step">
          <label htmlFor="r-outbound">
            <b>3</b>
            {t('route.exit')}
          </label>
          <ExitPicker
            id="r-outbound"
            choice={choice}
            options={outOptions}
            onChange={() => editor.setError('')}
            disabled={editor.saving}
          />
          {!outValid && (!choice.multi || choice.invalid.length > 0) && (
            <small>{t('route.unavailable')}</small>
          )}
        </div>
        {!multiple && (
          <>
            <div className="om-rule-extra">
              <Field label={t('route.name')} id="r-name">
                <input
                  id="r-name"
                  className="om-input"
                  maxLength={128}
                  placeholder={parsed.length ? autoName : t('route.newName')}
                  value={name}
                  onChange={(e) => setName(e.target.value)}
                />
              </Field>
              {!preset && (
                <div>
                  <span>{t('common.enable')}</span>
                  <Switch label={t('common.enable')} checked={enabled} onChange={setEnabled} />
                </div>
              )}
            </div>
            <div className="om-rule-review">
              <span title={from}>{from}</span>
              <ArrowRight size={13} />
              <span title={destination}>
                {destination}
                {parsed.length > 1 ? ' +' + (parsed.length - 1) : ''}
              </span>
              <ArrowRight size={13} />
              <strong title={choice.label}>{choice.label}</strong>
            </div>
          </>
        )}
        {existing && (
          <div role="status" className="om-duplicate-rule">
            <span>
              {t('plus.presetDuplicate')} · {labels.name(existing)} → {labels.ruleExit(existing)}
            </span>
            <Button size="sm" onClick={() => edit(existing)}>
              {t('common.edit')}
            </Button>
          </div>
        )}
        {!existing && enabled && (shadow || (tier === 'global' && kind === 'final')) && (
          <div className="om-rule-warning">
            <WarningCircle size={17} />
            {t(shadow ? 'route.shadow' : 'route.allWarn')}
          </div>
        )}
      </form>
    </NativeModal>
  );
}
