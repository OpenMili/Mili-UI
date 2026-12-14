import { usePanel } from '@/context/PanelContext';
import { FULL_NAME, SHORT_NAME } from '@/lib/brand';

export function Brand({ expanded = false }: { expanded?: boolean }) {
  const { t } = usePanel();
  return (
    <span className="om-wordmark" title={FULL_NAME}>
      <img src="/favicon.svg" alt="" width={38} height={38} />
      <span>
        <span className="om-brand-name">{SHORT_NAME}</span>
        {expanded && <small>{t('app.title')}</small>}
      </span>
    </span>
  );
}
