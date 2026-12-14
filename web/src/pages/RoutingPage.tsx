import { Fragment, useState } from 'react';
import { SelectAll, toggleItems } from '@/components/routing/SelectAll';
import { RuleBatchBar } from '@/components/routing/RuleBatchBar';
import { useSearchParams } from 'react-router-dom';
import { usePageAction } from '@/lib/usePageAction';
import {
  ArrowDown,
  ArrowUp,
  ArrowsDownUp,
  ArrowCounterClockwise,
  Books,
  DotsSixVertical,
  Crosshair,
  GlobeHemisphereWest,
  PencilSimple,
  Plus,
  Prohibit,
  Trash,
  X,
} from '@phosphor-icons/react';
import { usePanel } from '@/context/PanelContext';
import { ListFilter } from '@/components/ui/ListFilter';
import { Button, Card, ConfirmDialog, Switch } from '@/components/ui/primitives';
import { RuleLibrary, useRuleLibrary } from '@/components/ui/RuleLibrary';
import { RuleEditor, type EditorState } from '@/components/routing/RuleEditor';
import { RouteTest } from '@/components/routing/RouteTest';
import { useRouteLabels } from '@/components/routing/labels';
import type { RoutingRule, RoutingTier } from '@/types/panel';

export function RoutingPage() {
  const { nodes, subscriptions, rules, moveRule, toggleRule, deleteRule, resetRules, t, pushToast, onErr } =
    usePanel();
  const labels = useRouteLabels();
  const presets = useRuleLibrary();
  const [params, setParams] = useSearchParams();
  const [query, setQuery] = useState('');
  const [library, setLibrary] = useState<string[]>();
  const [picked, setPicked] = useState<string[]>([]);
  const [editor, setEditor] = useState<EditorState>();
  const [remove, setRemove] = useState<RoutingRule>();
  const [reset, setReset] = useState(false);
  const [test, setTest] = useState(params.get('tab') === 'simulate');
  const [busy, setBusy] = useState(false);
  const [dragging, setDragging] = useState('');
  const [over, setOver] = useState('');
  const target = params.get('target') || '';
  const scope = params.get('scope') ?? params.get('tab');
  const tier: RoutingTier = target && (scope === 'node' || scope === 'subscription') ? scope : 'global';
  const ids = tier === 'global' ? [] : [target];
  const scoped = ids.length > 0;
  const term = query.trim().toLowerCase();
  const filtered = !!term || scoped;
  const scopedPort = tier === 'node' ? nodes.find((n) => n.id === target)?.port : undefined;
  const positions = new Map(rules.map((rule, index) => [rule.id, index]));
  const visible = rules.filter(
    (r) =>
      (!scoped ||
        (r.tier === tier && r.targetIds.includes(target)) ||
        (scopedPort != null && r.tier === 'port' && r.targetIds.includes(String(scopedPort)))) &&
      (!term ||
        [
          labels.name(r),
          labels.source(r),
          labels.scope(r.tier),
          r.matchType,
          labels.match(r.matchType),
          labels.ruleExit(r),
          ...(r.outboundTags ?? []).flatMap((tag) => [tag, labels.exit(tag), labels.server(tag)]),
          labels.server(r.outboundTag),
          r.outboundTag,
          ...(r.matchValues ?? []),
        ].some((v) => v.toLowerCase().includes(term))),
  );
  const pickedSet = new Set(picked);
  const selection = visible.filter((rule) => pickedSet.has(rule.id));
  const selectedIDs = selection.map((r) => r.id);
  const clearSelection = () => setPicked([]);
  const allVisible = (compact: boolean) => (
    <SelectAll
      visible={visible.map((r) => r.id)}
      selected={selectedIDs}
      onChange={setPicked}
      disabled={busy}
      compact={compact}
    />
  );
  function clearFilter() {
    clearSelection();
    setQuery('');
    if (scoped) {
      const next = new URLSearchParams(params);
      next.delete('target');
      next.delete('scope');
      next.delete('tab');
      setParams(next);
    }
  }
  const edit = (rule: RoutingRule) => setEditor({ rule, tier: rule.tier, ids: rule.targetIds ?? [] });
  usePageAction(() => setEditor({ tier, ids }), undefined, (id) => {
    const rule = rules.find((item) => item.id === id);
    if (rule) edit(rule);
  });
  async function run(action: () => Promise<void>) {
    if (busy) return;
    setBusy(true);
    try {
      await action();
    } catch (err) {
      onErr(err, t('nav.routing'));
    } finally {
      setBusy(false);
    }
  }
  const defaults = [
    subscriptions
      .filter((s) => s.overrideOutboundTag)
      .map((s) => s.name + ' → ' + labels.exit(s.overrideOutboundTag!)),
    nodes
      .filter((n) => n.outboundTag && n.outboundTag !== 'direct')
      .map((n) => n.remark + ' → ' + labels.exit(n.outboundTag)),
  ];
  const bindings = (start: number, end: number) =>
    defaults.map((list, i) =>
      list.length && i >= start && i < end ? (
        <div key={i} className="om-route-binding">
          <strong>{t(i === 0 ? 'route.subDefault' : 'route.nodeDefault')}</strong>
          <span className="om-route-subject" title={list.join(' · ')}>
            {list.join(' · ')}
          </span>
        </div>
      ) : null,
    );
  const enabled = rules.filter((r) => r.enabled).length;
  return (
    <div className="om-routes">
      <div className="om-route-bar">
        <ListFilter
          label={t('plus.rulesSearch')}
          value={query}
          change={(value) => {
            setQuery(value);
            clearSelection();
          }}
          count={visible.length}
          total={rules.length}
        />
        <div className="om-route-buttons">
          <Button id="route-test" size="sm" onClick={() => setTest(true)}>
            <Crosshair size={17} />
            {t('routing.tabSimulate')}
          </Button>
          <Button id="open-library" size="sm" onClick={() => setLibrary([])}>
            <Books size={17} />
            {t('plus.library')}
            <span className="om-route-n">{presets.length}</span>
          </Button>
          <Button variant="primary" size="sm" id="add-rule" onClick={() => setEditor({ tier, ids })}>
            <Plus size={16} weight="bold" />
            {t('routing.addRule')}
          </Button>
        </div>
      </div>
      {filtered && (
        <div className="om-route-filter">
          {scoped && (
            <button onClick={clearFilter} type="button" title={t('ux.clearFilters')}>
              {labels.source({ tier, targetIds: ids })}
              <X size={13} />
            </button>
          )}
          <span>{t('plus.filterOrder')}</span>
        </div>
      )}
      <Card className="om-route-card">
        <header className="om-route-header">
          <div>
            {visible.length > 0 && <div className="om-route-mobile-all">{allVisible(false)}</div>}
            <h2>{t('route.list')}</h2>
            <span className="om-route-n" title={t('common.enable')}>
              {enabled} / {rules.length}
            </span>
          </div>
          <span className="om-route-order">{t('route.order')}</span>
          <button
            type="button"
            id="reset-rules"
            disabled={busy || !!selection.length}
            onClick={() => setReset(true)}
          >
            <ArrowCounterClockwise size={15} />
            {t('route.reset')}
          </button>
        </header>
        {visible.length > 0 ? (
          <table className="om-route-table" aria-label={t('route.list')}>
            <thead>
              <tr>
                <th className="om-route-pick">{allVisible(true)}</th>
                <th>{t('routing.colOrder')}</th>
                <th>{t('routing.colName')}</th>
                <th>{t('route.source')}</th>
                <th>{t('route.dest')}</th>
                <th>{t('route.exit')}</th>
                <th>{t('common.enable')}</th>
                <th>{t('common.actions')}</th>
              </tr>
            </thead>
            <tbody>
              {visible.map((rule) => {
                const idx = positions.get(rule.id)!,
                  before = rules[idx - 1]?.afterDefaults ?? 0,
                  after = rule.afterDefaults ?? 0;
                const server = rule.outboundTags?.length
                  ? labels.members(rule.outboundTags)
                  : labels.server(rule.outboundTag);
                const available = rule.outboundTags?.length
                  ? labels.individual.some((o) => rule.outboundTags?.includes(o.value))
                  : labels.options.some((o) => o.value === rule.outboundTag);
                const name = labels.name(rule),
                  values = rule.matchValues ?? [];
                const checked = pickedSet.has(rule.id);
                const mayMove = !busy && !filtered && selection.length === 0;
                const draggable = mayMove && rules.length > 1;
                const canUp = mayMove && (idx > 0 || after > 0);
                const action = (
                  label: string,
                  handle: () => void,
                  icon: React.ReactNode,
                  disabled = false,
                  cls = '',
                ) => (
                  <button
                    type="button"
                    className={cls}
                    aria-label={label + ' ' + name}
                    title={label}
                    disabled={disabled || busy}
                    onClick={handle}
                  >
                    {icon}
                  </button>
                );
                return (
                  <Fragment key={rule.id}>
                    {!filtered &&
                      after > before &&
                      defaults.slice(before, after).some((x) => x.length > 0) && (
                        <tr className="om-route-boundary">
                          <td colSpan={8}>{bindings(before, after)}</td>
                        </tr>
                      )}
                    <tr
                      data-rule={rule.id}
                      data-enabled={rule.enabled}
                      data-selected={checked}
                      data-drag={dragging === rule.id ? 'source' : over === rule.id ? 'target' : undefined}
                      onDragOver={(e) => {
                        if (dragging && draggable) {
                          e.preventDefault();
                          setOver(rule.id);
                        }
                      }}
                      onDrop={(e) => {
                        e.preventDefault();
                        if (draggable && dragging && dragging !== rule.id)
                          void run(() => moveRule(dragging, { targetId: rule.id }));
                        setDragging('');
                        setOver('');
                      }}
                    >
                      <td className="om-route-pick">
                        <label>
                          <input
                            type="checkbox"
                            disabled={busy}
                            checked={checked}
                            aria-label={t('route.selectRule', { name })}
                            onChange={(e) => setPicked(toggleItems(selectedIDs, [rule.id], e.target.checked))}
                          />
                        </label>
                      </td>
                      <td className="om-route-index">
                        <span
                          draggable={draggable}
                          title={draggable ? t('route.drag') : undefined}
                          onDragStart={(e) => {
                            e.dataTransfer.effectAllowed = 'move';
                            e.dataTransfer.setData('text/plain', rule.id);
                            setDragging(rule.id);
                          }}
                          onDragEnd={() => {
                            setDragging('');
                            setOver('');
                          }}
                        >
                          {rules.length > 1 && <DotsSixVertical size={15} weight="bold" />}
                          {idx + 1}
                        </span>
                      </td>
                      <th scope="row">
                        <button className="om-route-name" onClick={() => edit(rule)} title={name}>
                          {name}
                        </button>
                        <small>{t('plus.recent', { count: rule.hitCount || 0 })}</small>
                      </th>
                      <td data-label={t('route.source')}>
                        <div>
                          <span className="om-route-subject" title={labels.source(rule)}>
                            {labels.source(rule)}
                          </span>
                          {rule.tier !== 'global' && (
                            <small>
                              {labels.scope(rule.tier)}
                              {rule.tier === 'port' &&
                              !nodes.some((n) => n.enabled && rule.targetIds.includes(String(n.port)))
                                ? ' · ' + t('route.unsavedPort')
                                : ''}
                            </small>
                          )}
                        </div>
                      </td>
                      <td data-label={t('route.dest')}>
                        <div title={values.join(', ')}>
                          <span>
                            {rule.matchType === 'final' ? t('route.destAll') : values[0]}
                            {values.length > 1 && <em>+{values.length - 1}</em>}
                          </span>
                          {rule.matchType !== 'final' && <small>{labels.match(rule.matchType)}</small>}
                        </div>
                      </td>
                      <td data-label={t('route.exit')}>
                        <div>
                          <span className="om-route-exit" data-kind={!available ? 'block' : rule.outboundTag}>
                            {rule.outboundTag === 'block' || !available ? (
                              <Prohibit size={14} />
                            ) : (
                              <GlobeHemisphereWest size={14} />
                            )}
                            {labels.ruleExit(rule)}
                          </span>
                          {!available ? (
                            <small className="text-warning">{t('detail.unavailable')}</small>
                          ) : (
                            server && (
                              <small className="om-route-subject" title={server}>
                                {server}
                              </small>
                            )
                          )}
                        </div>
                      </td>
                      <td className="om-route-toggle">
                        <Switch
                          checked={rule.enabled}
                          label={name}
                          disabled={busy}
                          onChange={() => void run(() => toggleRule(rule.id))}
                        />
                      </td>
                      <td className="om-route-actions">
                        <div>
                          {action(
                            t('route.up'),
                            () => void run(() => moveRule(rule.id, { direction: 'up' })),
                            <ArrowUp />,
                            !canUp,
                          )}
                          {action(
                            t('route.down'),
                            () => void run(() => moveRule(rule.id, { direction: 'down' })),
                            <ArrowDown />,
                            !mayMove || idx === rules.length - 1,
                          )}
                          {action(t('common.edit'), () => edit(rule), <PencilSimple />)}
                          {action(
                            t('common.delete'),
                            () => setRemove(rule),
                            <Trash />,
                            false,
                            'om-route-delete',
                          )}
                        </div>
                      </td>
                    </tr>
                  </Fragment>
                );
              })}
            </tbody>
          </table>
        ) : (
          <div className="om-route-empty">
            <ArrowsDownUp size={25} />
            <strong>{t(filtered ? 'detail.noMatches' : 'route.empty')}</strong>
            <button type="button" onClick={() => (filtered ? clearFilter() : setLibrary([]))}>
              {t(filtered ? 'ux.clearFilters' : 'plus.library')}
            </button>
          </div>
        )}
        {!filtered && (
          <footer>
            {bindings(rules.at(-1)?.afterDefaults ?? 0, 2)}
            <div className="om-route-fallback">
              <span>{t('route.fallback')}</span>
              <GlobeHemisphereWest size={15} />
              <strong>{t('detail.direct')}</strong>
            </div>
          </footer>
        )}
      </Card>
      {selection.length > 0 && (
        <RuleBatchBar items={selection} busy={busy} clear={clearSelection} run={run} />
      )}
      {library && (
        <RuleLibrary
          items={presets}
          scope={tier}
          targets={ids}
          initial={library}
          close={() => setLibrary(undefined)}
          choose={(choices) => {
            setLibrary(undefined);
            setEditor({ tier, ids, presets: choices });
          }}
        />
      )}
      {editor && (
        <RuleEditor
          key={editor.rule?.id ?? 'new'}
          initial={editor}
          back={
            editor.presets
              ? () => {
                  setLibrary(editor.presets!.map((p) => p.id));
                  setEditor(undefined);
                }
              : undefined
          }
          close={() => setEditor(undefined)}
          edit={edit}
          saved={clearFilter}
        />
      )}
      {test && (
        <RouteTest
          node={tier === 'node' ? target : ''}
          sub={tier === 'subscription' ? target : ''}
          close={() => {
            setTest(false);
            if (params.get('tab') === 'simulate') setParams({}, { replace: true });
          }}
        />
      )}
      <ConfirmDialog
        open={!!remove}
        onClose={() => setRemove(undefined)}
        onConfirm={() => {
          if (remove) void run(() => deleteRule(remove.id));
        }}
        title={t('routing.deleteTitle')}
        description={t('routing.deleteDesc', { name: remove ? labels.name(remove) : '' })}
        cancelLabel={t('common.cancel')}
        confirmLabel={t('common.confirmDelete')}
      />
      <ConfirmDialog
        open={reset}
        onClose={() => setReset(false)}
        onConfirm={() =>
          void run(async () => {
            await resetRules();
            clearFilter();
            pushToast({ tone: 'success', title: t('route.restored') });
          })
        }
        title={t('route.resetTitle')}
        description={t('route.resetInfo', { count: rules.length })}
        cancelLabel={t('common.cancel')}
        confirmLabel={t('route.reset')}
      />
    </div>
  );
}
