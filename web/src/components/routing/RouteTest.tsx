import { useEffect, useState } from 'react';
import { ArrowRight, MagnifyingGlass, WarningCircle } from '@phosphor-icons/react';
import { apiClient } from '@/lib/apiClient';
import { usePanel } from '@/context/PanelContext';
import { Button, Field, NativeModal } from '@/components/ui/primitives';
import { Select } from '@/components/ui/Select';
import { useRouteLabels } from './labels';

type Result = Awaited<ReturnType<typeof apiClient.simulateRouting>>;
export function RouteTest({
  close,
  sub = '',
  node = '',
}: {
  close: () => void;
  sub?: string;
  node?: string;
}) {
  const { nodes, subscriptions, rules, t } = usePanel();
  const labels = useRouteLabels();
  const [sid, setSid] = useState(sub);
  const [nid, setNid] = useState(node || nodes[0]?.id || '');
  const [port, setPort] = useState('');
  const [target, setTarget] = useState('');
  const [response, setResponse] = useState<Result>();
  const [error, setError] = useState(false);
  const [pending, setPending] = useState(false);
  const account = subscriptions.find((s) => s.id === sid);
  const available = nodes.filter((n) => !account || account.nodeIds.includes(n.id));
  const manual = !sid && (!available.length || nid === ':port');
  const chosen = manual ? undefined : (available.find((n) => n.id === nid) ?? available[0]);
  const winner = response?.steps.find((s) => s.hit);
  const row = rules.find((r) => r.id === winner?.ruleId);
  const fallback =
    winner?.source === 'subscription'
      ? 'route.subDefault'
      : winner?.source === 'node'
        ? 'route.nodeDefault'
        : 'route.fallback';
  const text = target.trim();
  const ready =
    !!text &&
    (!sid || !!chosen) &&
    (!manual || !port || (/^\d+$/.test(port) && Number(port) > 0 && Number(port) < 65536));
  useEffect(() => {
    setResponse(undefined);
    setError(false);
  }, [text, sid, nid, port]);
  return (
    <NativeModal
      open
      onClose={close}
      title={t('routing.tabSimulate')}
      subtitle={t('route.testOnly')}
      size="sm"
      closeLabel={t('common.close')}
    >
      <form
        className="om-route-form"
        onSubmit={async (e) => {
          e.preventDefault();
          if (!ready || pending) return;
          setPending(true);
          setError(false);
          setResponse(undefined);
          try {
            const data = await apiClient.simulateRouting({
              subscriptionId: sid,
              nodeId: chosen?.id || '',
              inboundPort: manual && port ? Number(port) : undefined,
              target: text,
            });
            setResponse(data);
          } catch {
            setError(true);
          } finally {
            setPending(false);
          }
        }}
      >
        <Field id="sim-sub" label={t('routing.simSubCred')}>
          <Select
            id="sim-sub"
            value={sid}
            onValueChange={setSid}
            disabled={pending}
            options={[
              { value: '', label: t('route.noSub') },
              ...subscriptions.map((s) => ({ value: s.id, label: s.name })),
            ]}
          />
        </Field>
        {(available.length > 0 || !!sid) && (
          <Field id="sim-node" label={t('routing.simInbound')}>
            <Select
              disabled={pending || !available.length}
              id="sim-node"
              value={manual ? ':port' : chosen?.id || ''}
              onValueChange={setNid}
              options={
                available.length
                  ? [
                      ...available.map((n) => ({ value: n.id, label: n.remark + ' · :' + n.port })),
                      ...(!sid ? [{ value: ':port', label: t('route.simPort') }] : []),
                    ]
                  : [{ value: '', label: t(sid ? 'route.unbound' : 'route.globalTest') }]
              }
            />
          </Field>
        )}
        {manual && (
          <Field id="sim-port" label={t('route.portOptional')}>
            <input
              id="sim-port"
              className="om-input"
              disabled={pending}
              inputMode="numeric"
              maxLength={5}
              placeholder="443"
              value={port}
              onChange={(e) => setPort(e.target.value)}
            />
          </Field>
        )}
        <Field id="sim-host" label={t('routing.simTarget')}>
          <input
            autoFocus
            id="sim-host"
            className="om-input"
            disabled={pending}
            value={target}
            required
            maxLength={300}
            placeholder="example.com:443"
            onChange={(e) => setTarget(e.target.value)}
          />
        </Field>
        <Button variant="primary" id="route-run-test" type="submit" disabled={!ready || pending}>
          <MagnifyingGlass size={16} />
          {t(pending ? 'update.checking' : 'routing.tabSimulate')}
        </Button>
        {error && (
          <div role="alert" className="om-rule-warning">
            {t('route.failedTest')}
          </div>
        )}
        {response && winner && (
          <div role="status" className="om-route-result">
            <span>{t('route.testResult')}</span>
            <div>
              {row ? '#' + (rules.indexOf(row) + 1) + ' ' + labels.name(row) : t(fallback)}{' '}
              <ArrowRight size={15} />
              <strong>
                {response.outboundTags?.length
                  ? t('plus.autoGroup') + ' · ' + labels.members(response.outboundTags)
                  : labels.exit(response.finalOutbound)}
              </strong>
            </div>
            {winner.outbound !== response.finalOutbound && (
              <p className="om-rule-warning">{t('route.unavailable')}</p>
            )}
            {response.unverified && (
              <p className="om-rule-warning">
                <WarningCircle size={15} />
                {t('route.unknownTest')}
              </p>
            )}
          </div>
        )}
      </form>
    </NativeModal>
  );
}
