/** The longest layer name the server accepts, in characters. */
export const MAX_LAYER_NAME_LENGTH = 64;

/** Why `name` can't be a layer name, or null when it can. Mirrors the server's rules. */
export function layerNameError(name: string): string | null {
  if (!name) return 'Enter a name.';
  if (name !== name.trim()) return 'The name can’t start or end with spaces.';
  if ([...name].length > MAX_LAYER_NAME_LENGTH) {
    return `The name can have at most ${MAX_LAYER_NAME_LENGTH} characters.`;
  }
  if (name === '.' || name === '..') return `“${name}” is not allowed as a name.`;
  if (name.includes('/')) return 'The name can’t contain “/”.';
  if (/\p{Cc}/u.test(name)) return 'The name can’t contain control characters.';
  return null;
}

/** A layer name for a picked file: its name without the extension, made valid where it isn't. */
export function layerNameFromFile(fileName: string): string {
  const stem = fileName.replace(/\.(geo)?json$/i, '').replace(/[/\p{Cc}]/gu, '-');
  return [...stem].slice(0, MAX_LAYER_NAME_LENGTH).join('').trim();
}
