import { useState } from 'react';
import { usePanel } from '@/context/PanelContext';
import { useEditorSave } from '@/lib/useEditorSave';
import { Select } from './Select';
import { Button, Field, NativeModal } from './primitives';
import type { Subscription } from '@/types/panel';

export function SubscriptionBatchBar({ items, clear }: { items: Subscription[]; clear: () => void }) {
  const { t, nodes, batchSubscriptions, pushToast } = usePanel();
  const editor = useEditorSave();
  const [open, setOpen] = useState(false);
  const [op, setOp] = useState('extend');
  const [value, setValue] = useState('30');
  const [snapshot, setSnapshot] = useState<Subscription[]>([]);
  const [nodeIds, setNodeIds] = useState<string[]>([]);
  const count = open ? snapshot.length : items.length;
  const binding = op === 'attach' || op === 'detach';
  const active = new Set(nodes.filter((n) => n.enabled).map((n) => n.id));
  const changed = binding
    ? snapshot.filter((s) => nodeIds.some((id) => s.nodeIds.includes(id) === (op === 'detach')))
    : snapshot;
  const blocked =
    op === 'detach'
      ? changed.filter((s) => !s.nodeIds.some((id) => active.has(id) && !nodeIds.includes(id)))
      : [];
  const invalid = !count || !changed.length || blocked.length > 0 || editor.saving;
  const actions = [
    ['extend', t('plus.extend')],
    ['attach', t('plus.attach')],
    ['detach', t('plus.detach')],
    ['group', t('plus.changeGroup')],
    ['quota', t('subs.cycleQuotaLabel')],
    ['reset', t('plus.reset')],
    ['enable', t('plus.batchEnable')],
    ['disable', t('plus.batchDisable')],
  ];
  const label = actions.find(([id]) => id === op)?.[1];
  function submit(event: React.FormEvent) {
    event.preventDefault();
    if (invalid) return;
    const patch: Omit<import('@/lib/apiClient').SubscriptionBatch, 'ids'> =
      op === 'attach' || op === 'detach'
        ? { nodeAction: op, nodeIds }
        : op === 'extend'
          ? { extendDays: Number(value) }
          : op === 'group'
            ? { group: value.trim() }
            : op === 'quota'
              ? { quotaPerCycleGB: Number(value) }
              : op === 'reset'
                ? { resetUsage: true }
                : { enabled: op === 'enable' };
    void editor.submit(
      () => batchSubscriptions({ ids: changed.map((item) => item.id), ...patch }),
      () => {
        setOpen(false);
        clear();
      },
      () => pushToast({ tone: 'success', title: label || t('common.save'), detail: String(changed.length) }),
    );
  }
  if (!items.length && !open) return null;
  return (
    <>
      <div className="om-batch-bar flex flex-wrap items-center gap-2 border border-accent/35 rounded-xl bg-surface px-3 py-2">
        <span role="status" className="caption-3 text-accent mr-auto">
          {t('nodes.batchSelected', { count })}
        </span>
        <Button size="sm" variant="ghost" onClick={clear}>
          {t('common.cancel')}
        </Button>
        <Button
          size="sm"
          variant="primary"
          onClick={() => {
            editor.setError('');
            setSnapshot(items);
            setNodeIds([]);
            setOp('extend');
            setValue('30');
            setOpen(true);
          }}
        >
          {t('plus.manage')}
        </Button>
      </div>
      <NativeModal
        size="sm"
        open={open}
        title={t('plus.manage')}
        dismissible={!editor.saving}
        onClose={() => setOpen(false)}
        footer={
          <>
            <Button disabled={editor.saving} onClick={() => setOpen(false)}>
              {t('common.cancel')}
            </Button>
            <Button
              type="submit"
              form="sub-batch"
              disabled={invalid}
              variant={op === 'detach' || op === 'disable' || op === 'reset' ? 'danger' : 'primary'}
            >
              {label} · {changed.length}
            </Button>
          </>
        }
      >
        <form className="space-y-4" id="sub-batch" onSubmit={submit}>
          <details className="om-batch-preview">
            <summary>{t('nodes.batchSelected', { count })}</summary>
            <ul>
              {snapshot.map((item) => (
                <li key={item.id}>{item.name}</li>
              ))}
            </ul>
          </details>
          <Select
            id="batch-action"
            aria-label={t('common.actions')}
            options={actions.map(([value, label]) => ({ value, label }))}
            value={op}
            onValueChange={(next) => {
              setOp(next);
              setNodeIds([]);
              setValue(next === 'extend' ? '30' : '');
              editor.setError('');
            }}
          />
          {binding && (
            <div className="space-y-2">
              <div className="max-h-56 overflow-y-auto rounded-xl border border-border divide-y divide-border">
                {nodes.map((n) => {
                  const disabled =
                    op === 'attach' ? !n.enabled : !snapshot.some((item) => item.nodeIds.includes(n.id));
                  return (
                    <label
                      key={n.id}
                      className="flex items-center gap-2 p-2.5 text-sm has-disabled:opacity-50 hover:bg-hover"
                    >
                      <input
                        type="checkbox"
                        disabled={disabled}
                        value={n.id}
                        checked={nodeIds.includes(n.id)}
                        onChange={(e) =>
                          setNodeIds(
                            e.target.checked ? [...nodeIds, n.id] : nodeIds.filter((id) => id !== n.id),
                          )
                        }
                      />
                      <span className="truncate">{n.remark}</span>
                      <span className="text-xs text-ink-muted ml-auto">
                        {n.enabled ? n.port : t('common.disabled')}
                      </span>
                    </label>
                  );
                })}
                {!nodes.length && <p className="p-3 text-sm text-ink-muted">{t('plus.noLine')}</p>}
              </div>
              <p role="status" className="text-sm text-ink-secondary">
                {t('plus.affected', { count: changed.length, skipped: count - changed.length })}
              </p>
              {blocked.length > 0 && (
                <p role="alert" className="text-sm text-danger break-words">
                  {t('plus.keepLine')} ·{' '}
                  {blocked
                    .slice(0, 4)
                    .map((s) => s.name)
                    .join(' · ')}
                  {blocked.length > 4 ? ' …' : ''}
                </p>
              )}
            </div>
          )}
          {op === 'group' ? (
            <Field id="batch-value" label={t('plus.group')}>
              <input
                className="om-input"
                maxLength={48}
                id="batch-value"
                value={value}
                placeholder={t('plus.ungrouped')}
                onChange={(e) => setValue(e.target.value)}
              />
            </Field>
          ) : (
            (op === 'extend' || op === 'quota') && (
              <Field id="batch-value" label={op === 'extend' ? t('plus.days') : t('subs.cycleQuotaLabel')}>
                <input
                  className="om-input"
                  required
                  id="batch-value"
                  type="number"
                  min={op === 'extend' ? 1 : 0}
                  step={op === 'extend' ? 1 : 'any'}
                  max={op === 'extend' ? 3650 : undefined}
                  value={value}
                  onChange={(e) => setValue(e.target.value)}
                />
              </Field>
            )
          )}
          {op === 'extend' && <p className="text-sm text-ink-secondary">{t('plus.batchHint')}</p>}
          {editor.error && (
            <p className="text-danger text-sm" role="alert">
              {editor.error}
            </p>
          )}
        </form>
      </NativeModal>
    </>
  );
}
