import type { Address } from '../api/types';

/** The house number with its addition, e.g. "12a"; '' when the address has none. */
export function formatHouseNumber(address: Address): string {
  if (address.houseNumber === undefined) return '';
  return `${address.houseNumber}${address.numberAddition ?? ''}`;
}

/** One line for an address suggestion, e.g. "Hauptstraße 12a, 53111 Bonn (Beuel)". */
export function formatAddress(address: Address): string {
  const street = [address.street, formatHouseNumber(address)].filter(Boolean).join(' ');
  const place = [address.postcode, address.city].filter(Boolean).join(' ');
  const district = address.district ? ` (${address.district})` : '';
  return [street, place].filter(Boolean).join(', ') + district;
}
