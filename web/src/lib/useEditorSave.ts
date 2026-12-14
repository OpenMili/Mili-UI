import { useRef, useState } from 'react';
import { usePanel } from '@/context/PanelContext';
import { ApiError } from './apiClient';

export function useEditorSave() {
  const { onErr, t } = usePanel();
  const submitting = useRef(false);
  const [saving, setSaving] = useState(false);
  const [error, setError] = useState('');

  async function submit<T>(perform: () => Promise<T>, close: () => void, afterSave?: (item: T) => void) {
    if (submitting.current) return;
    submitting.current = true;
    setSaving(true);
    setError('');
    let item: T;
    try {
      item = await perform();
    } catch (failure) {
      if (failure instanceof ApiError && (failure.saved || failure.status === 401)) {
        close();
        onErr(failure, t('common.save'));
      } else {
        setError(failure instanceof ApiError ? failure.message : t('ux.offline'));
      }
      return;
    } finally {
      submitting.current = false;
      setSaving(false);
    }
    close();
    afterSave?.(item);
  }
  return { saving, error, setError, submit };
}
