import { useEffect, useState } from 'react';
import { Button } from '@mui/material';
import SymbolIcon from '@/components/symbols/SymbolIcon';

type CopyState = 'idle' | 'copied' | 'failed';

/** Copies `text` to the clipboard and says so on the button for a moment.
 * The clipboard API is unavailable on insecure origins, hence the failure
 * state (the caller should keep the text selectable as a fallback). */
export default function CopyButton({ text, label }: { text: string; label?: string }) {
  const [state, setState] = useState<CopyState>('idle');

  useEffect(() => {
    if (state === 'idle') return;
    const timer = setTimeout(() => setState('idle'), 2000);
    return () => clearTimeout(timer);
  }, [state]);

  const copy = async () => {
    try {
      await navigator.clipboard.writeText(text);
      setState('copied');
    } catch {
      setState('failed');
    }
  };

  return (
    <Button size="small" startIcon={<SymbolIcon name="content_copy" />} onClick={copy}>
      {state === 'copied' ? 'Copied' : state === 'failed' ? 'Copy failed' : (label ?? 'Copy')}
    </Button>
  );
}
