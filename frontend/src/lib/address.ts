import type { Address, GeoObject } from '../api/types';

/** The address fields of a geo object. */
export type GeoObjectAddress = Required<
  Pick<GeoObject, 'street' | 'housenumber' | 'postcode' | 'city' | 'cityDistrict'>
>;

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

/** The geo object address fields that `address` fills in. */
export function geoObjectAddress(address: Address): GeoObjectAddress {
  return {
    street: address.street,
    housenumber: formatHouseNumber(address),
    postcode: address.postcode ?? '',
    city: address.city,
    cityDistrict: address.district,
  };
}
