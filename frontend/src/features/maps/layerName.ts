import type { TFunction } from 'i18next';

/** The longest layer name the server accepts, in characters. */
export const MAX_LAYER_NAME_LENGTH = 64;

/** Why `name` can't be a layer name, or null when it can. Mirrors the server's rules. */
export function layerNameError(name: string, t: TFunction): string | null {
  if (!name) return t('layerName.enterName');
  if (name !== name.trim()) return t('layerName.noLeadingTrailingSpaces');
  if ([...name].length > MAX_LAYER_NAME_LENGTH) {
    return t('layerName.tooLong', { max: MAX_LAYER_NAME_LENGTH });
  }
  if (name === '.' || name === '..') return t('layerName.notAllowed', { name });
  if (name.includes('/')) return t('layerName.noSlash');
  if (/\p{Cc}/u.test(name)) return t('layerName.noControlChars');
  return null;
}

/** A layer name for a picked file: its name without the extension, made valid where it isn't. */
export function layerNameFromFile(fileName: string): string {
  const stem = fileName.replace(/\.(geo)?json$/i, '').replace(/[/\p{Cc}]/gu, '-');
  return [...stem].slice(0, MAX_LAYER_NAME_LENGTH).join('').trim();
}
