import {
  Checkbox,
  Table,
  TableBody,
  TableCell,
  TableContainer,
  TableHead,
  TableRow,
  TableSortLabel,
} from '@mui/material';
import { useTranslation } from 'react-i18next';
import type { Group } from '../../api/types';
import type { SortDirection } from '../../lib/sort';
import GroupRow from './GroupRow';
import type { GroupSortKey } from './groupSort';
import './GroupsListCard.scss';

export default function GroupsListCard({
  groups,
  selected,
  onToggleOne,
  onToggleAll,
  sortKey,
  sortDirection,
  onSort,
  onEdit,
  onDelete,
}: {
  groups: Group[];
  /** Groups before filtering, to tell "none yet" from "none match". */
  totalCount: number;
  selected: Set<string>;
  onToggleOne: (id: string, checked: boolean) => void;
  onToggleAll: (checked: boolean) => void;
  sortKey: GroupSortKey;
  sortDirection: SortDirection;
  onSort: (key: GroupSortKey) => void;
  onEdit: (g: Group) => void;
  onDelete: (g: Group) => void;
}) {
  const { t } = useTranslation();
  const allSelected = groups.length > 0 && groups.every((g) => selected.has(g.id));
  const someSelected = groups.some((g) => selected.has(g.id));

  const sortCell = (key: GroupSortKey, label: string) => (
    <TableCell sortDirection={sortKey === key ? sortDirection : false}>
      <TableSortLabel
        active={sortKey === key}
        direction={sortKey === key ? sortDirection : 'asc'}
        onClick={() => onSort(key)}
      >
        {label}
      </TableSortLabel>
    </TableCell>
  );

  return (
    <TableContainer>
      <Table stickyHeader size="small">
        <TableHead>
          <TableRow>
            <TableCell padding="checkbox">
              <Checkbox
                checked={allSelected}
                indeterminate={someSelected && !allSelected}
                disabled={groups.length === 0}
                onChange={(e) => onToggleAll(e.target.checked)}
                slotProps={{ input: { 'aria-label': t('groupsListCard.selectAll') } }}
              />
            </TableCell>
            {sortCell('name', t('common.name'))}
            <TableCell>{t('mapFormModal.tabs.permissions')}</TableCell>
            <TableCell>{t('groupDialog.ldapGroupDnLabel')}</TableCell>
            <TableCell>{t('groupDialog.oidcGroupClaimLabel')}</TableCell>
            {sortCell('createdAt', t('mapsList.columns.created'))}
            <TableCell>{t('mapsList.actions')}</TableCell>
          </TableRow>
        </TableHead>
        <TableBody>
          {groups.map((g) => (
            <GroupRow
              key={g.id}
              g={g}
              selected={selected.has(g.id)}
              onToggleSelect={(checked) => onToggleOne(g.id, checked)}
              onEdit={() => onEdit(g)}
              onDelete={() => onDelete(g)}
            />
          ))}
        </TableBody>
      </Table>
    </TableContainer>
  );
}
