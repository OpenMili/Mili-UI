import { useEffect, useRef } from 'react';
import { useLocation, useNavigate } from 'react-router-dom';

// Consume shortcuts once, so closing a dialog and going back cannot reopen it.
export function usePageAction(
  create: (nodeIds: string[]) => void,
  share?: (id: string) => void,
  edit?: (id: string) => void,
) {
  const location = useLocation();
  const navigate = useNavigate();
  const consumed = useRef<string | null>(null);
  useEffect(() => {
    const params = new URLSearchParams(location.search);
    const id = params.get('share');
    const target = params.get('edit');
    if ((!target && !id && params.get('action') !== 'new') || consumed.current === location.key) return;
    consumed.current = location.key;
    if (target) edit?.(target);
    else if (id) share?.(id);
    else create(location.state?.nodeIds ?? []);
    params.delete('share');
    params.delete('edit');
    params.delete('action');
    navigate({ pathname: location.pathname, search: params.toString() }, { replace: true });
  }, [location, navigate, create, share, edit]);
}
