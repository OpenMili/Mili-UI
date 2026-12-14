import { CaretDown } from '@phosphor-icons/react';
import { usePanel } from '@/context/PanelContext';

export function TargetSummary({
  count,
  preview,
  expanded,
  toggle,
  batch = false,
  disabled = false,
}: {
  count: number;
  preview: string;
  expanded: boolean;
  toggle: () => void;
  batch?: boolean;
  disabled?: boolean;
}) {
  const { t } = usePanel();
  return (
    <button
      type="button"
      className="om-target-summary"
      aria-expanded={expanded}
      aria-controls={batch ? 'batch-targets' : 'r-vals'}
      disabled={disabled}
      onClick={toggle}
    >
      <span className="om-target-total" aria-live="polite">
        {t(batch ? 'route.batchCount' : 'route.targetCount', { count })}
      </span>
      <span className="om-target-sample" aria-hidden="true">
        {expanded ? '' : preview}
      </span>
      <span className="om-target-toggle">
        {t(expanded ? 'route.collapse' : 'route.expandAll')}
        <CaretDown weight="bold" size={13} aria-hidden="true" />
      </span>
    </button>
  );
}
