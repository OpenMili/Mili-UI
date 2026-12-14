import { useState } from 'react';
import { ArrowSquareOut, Check, Pause, Trash, X } from '@phosphor-icons/react';
import { usePanel } from '@/context/PanelContext';
import { ApiError, type RuleBatch } from '@/lib/apiClient';
import { Button, NativeModal, Field } from '@/components/ui/primitives';
import { ExitPicker, useExitChoice } from './ExitPicker';
import type { RoutingRule } from '@/types/panel';
import { useRouteLabels } from './labels';

type Action = Exclude<RuleBatch, { action: 'create' }>;
export function RuleBatchBar({
  items,
  clear,
  busy,
  run,
}: {
  items: RoutingRule[];
  clear: () => void;
  busy: boolean;
  run: (fn: () => Promise<void>) => Promise<void>;
}) {
  const { batchRules, t, pushToast, refreshBootstrap } = usePanel();
  const labels = useRouteLabels();
  const [confirm, setConfirm] = useState<'outbound' | 'delete'>();
  const choice = useExitChoice('');
  const [error, setError] = useState('');
  const ids = items.map((x) => x.id);
  const count = items.length;
  const deleting = confirm === 'delete';
  const canSwitch =
    choice.valid &&
    items.some((x) =>
      choice.multi
        ? JSON.stringify(x.outboundTags) !== JSON.stringify(choice.members)
        : x.outboundTag !== choice.out,
    );
  function close() {
    setConfirm(undefined);
    setError('');
    choice.setOut('');
    choice.setMembers([]);
    choice.setMulti(false);
  }
  function perform(batch: Action) {
    void run(async () => {
      try {
        const result = await batchRules(batch);
        close();
        clear();
        pushToast({
          tone: 'success',
          title: t(batch.action === 'delete' ? 'route.deletedCount' : 'route.changedCount', {
            count: result.changed,
          }),
        });
      } catch (e) {
        if (e instanceof ApiError) {
          if (e.status === 404) {
            close();
            clear();
            pushToast({ tone: 'warning', title: t('route.staleBatch') });
            await refreshBootstrap();
            return;
          }
          if (e.status === 400) {
            const message = t('route.inactiveExit');
            if (confirm) setError(message);
            else pushToast({ tone: 'warning', title: message });
            return;
          }
          if (e.saved) {
            close();
            clear();
          }
        }
        throw e;
      }
    });
  }
  return (
    <>
      <div className="om-batch-bar om-rule-batch" role="group" aria-label={t('plus.manage')}>
        <strong role="status">{t('nodes.batchSelected', { count })}</strong>
        <button
          type="button"
          className="om-route-clear"
          disabled={busy}
          onClick={clear}
          aria-label={t('route.clearPicked')}
          title={t('route.clearPicked')}
        >
          <X size={15} />
        </button>
        <div>
          <Button
            id="rule-batch-enable"
            size="sm"
            variant="ghost"
            disabled={busy || items.every((i) => i.enabled)}
            onClick={() => perform({ action: 'enable', ids })}
          >
            <Check size={16} />
            {t('plus.batchEnable')}
          </Button>
          <Button
            id="rule-batch-disable"
            size="sm"
            variant="ghost"
            disabled={busy || items.every((i) => !i.enabled)}
            onClick={() => perform({ action: 'disable', ids })}
          >
            <Pause size={16} />
            {t('plus.batchDisable')}
          </Button>
          <Button id="rule-batch-outbound" size="sm" disabled={busy} onClick={() => setConfirm('outbound')}>
            <ArrowSquareOut size={16} />
            {t('nodes.batchOutbound')}
          </Button>
          <Button
            id="rule-batch-delete"
            size="sm"
            variant="dangerSubtle"
            disabled={busy}
            onClick={() => setConfirm('delete')}
          >
            <Trash size={16} />
            {t('common.delete')}
          </Button>
        </div>
      </div>
      {confirm && (
        <NativeModal
          open
          dismissible={!busy}
          onClose={close}
          title={deleting ? t('route.deleteMany', { count }) : t('nodes.batchOutbound') + ' · ' + count}
          size="sm"
          closeLabel={t('common.close')}
          footer={
            <>
              <Button disabled={busy} onClick={close}>
                {t('common.cancel')}
              </Button>
              <Button
                id="confirm-rule-batch"
                variant={deleting ? 'danger' : 'primary'}
                disabled={busy || (!deleting && !canSwitch)}
                onClick={() =>
                  perform(
                    deleting
                      ? { action: 'delete', ids, confirm: true }
                      : { action: 'outbound', ids, ...choice.payload },
                  )
                }
              >
                {t(deleting ? 'common.confirmDelete' : 'common.save')}
              </Button>
            </>
          }
        >
          <div className="om-route-form">
            {deleting && <p className="text-sm text-ink-secondary">{t('route.deleteWarn')}</p>}
            <ul className="om-rule-batch-list">
              {items.map((item) => (
                <li key={item.id}>
                  <strong>{labels.name(item)}</strong>
                  <span>{labels.ruleExit(item)}</span>
                </li>
              ))}
            </ul>
            {!deleting && (
              <Field id="batch-rule-out" label={t('route.exit')}>
                <ExitPicker
                  id="batch-rule-out"
                  disabled={busy}
                  choice={choice}
                  onChange={() => setError('')}
                  options={[{ value: '', label: t('route.pickExit'), disabled: true }, ...labels.options]}
                />
              </Field>
            )}
            {error && (
              <div role="alert" className="text-danger text-sm">
                {error}
              </div>
            )}
          </div>
        </NativeModal>
      )}
    </>
  );
}
