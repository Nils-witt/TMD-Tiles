import type { ApiClient } from '../api/ApiClient';
import { buildLabel } from './buildLabel';

/** Fetches GET /version for the footer: " · v1.2.3 · abc1234", only the short
 * commit for an untagged build, '' when the server reports neither. */
export async function fetchBuildInfo(api: ApiClient): Promise<string> {
  const info = await api.getVersion();
  const label = buildLabel(info.version, info.commit);
  return label && ' · ' + label;
}
