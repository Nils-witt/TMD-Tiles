import { useEffect, useRef, useState } from 'react';

// How long the picker has to rest before the color is saved. The browser
// reports every step of a drag through the picker.
const SAVE_DELAY_MS = 400;

/** A color swatch that opens the browser's color picker. It shows what the
 * user picks at once and calls `onSave` once they stop, so dragging through the
 * picker doesn't send a request per step. */
export default function LayerColorInput({
  label,
  color,
  className,
  disabled = false,
  onSave,
}: {
  label: string;
  color: string;
  className?: string;
  disabled?: boolean;
  onSave: (color: string) => Promise<void>;
}) {
  const [picked, setPicked] = useState<string | null>(null);
  const timer = useRef<number | undefined>(undefined);
  useEffect(() => () => window.clearTimeout(timer.current), []);

  const onChange = (value: string) => {
    setPicked(value);
    window.clearTimeout(timer.current);
    timer.current = window.setTimeout(() => {
      // Once saved (or failed) the saved color is shown again, unless the user
      // has picked another one in the meantime.
      void onSave(value)
        .catch(() => undefined)
        .finally(() => setPicked((cur) => (cur === value ? null : cur)));
    }, SAVE_DELAY_MS);
  };

  return (
    <input
      type="color"
      className={className}
      value={picked ?? color}
      aria-label={label}
      disabled={disabled}
      onChange={(e) => onChange(e.target.value)}
    />
  );
}
