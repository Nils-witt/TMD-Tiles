import type { GeoObject } from '../../../api/types';

export const emptyForm = {
  name: '',
  externalId: '',
  latitude: '',
  longitude: '',
  street: '',
  housenumber: '',
  postcode: '',
  city: '',
  cityDistrict: '',
};

export type GeoObjectForm = typeof emptyForm;

export function formFromObject(geoObject?: GeoObject): GeoObjectForm {
  if (!geoObject) return emptyForm;
  return {
    name: geoObject.name,
    externalId: geoObject.externalId ?? '',
    latitude: String(geoObject.latitude),
    longitude: String(geoObject.longitude),
    street: geoObject.street ?? '',
    housenumber: geoObject.housenumber ?? '',
    postcode: geoObject.postcode ?? '',
    city: geoObject.city ?? '',
    cityDistrict: geoObject.cityDistrict ?? '',
  };
}
