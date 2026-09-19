import type { MapSummary } from '../../api/types';
import { AliasesProvider } from './AliasesContext';
import AliasesPanelContent from './aliases-panel/AliasesPanelContent';

export default function AliasesPanel({ map }: { map: MapSummary }) {
  return (
    <AliasesProvider map={map}>
      <AliasesPanelContent map={map} />
    </AliasesProvider>
  );
}
