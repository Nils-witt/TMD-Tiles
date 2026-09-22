import { useMemo, useState } from 'react';
import { Box, Button, TextField } from '@mui/material';
import DeleteIcon from '@mui/icons-material/Delete';
import GroupAddIcon from '@mui/icons-material/GroupAdd';
import { useTranslation } from 'react-i18next';
import type { Group } from '../api/types';
import ErrorBanner from '../components/ErrorBanner';
import { useApi } from '../hooks/useApi';
import { useConfirm } from '../hooks/useConfirm';
import { useGroups } from '../hooks/useGroups';
import type { SortDirection } from '../lib/sort';
import GroupDialog, { type GroupFormValues } from './groups-page/GroupDialog';
import GroupsListCard from './groups-page/GroupsListCard';
import { filterGroups, sortGroups, type GroupSortKey } from './groups-page/groupSort';
import './users-page/UsersToolbar.scss';

export default function GroupsPage() {
  const { t } = useTranslation();
  const api = useApi();
  const confirm = useConfirm();
  const { groups, reloadGroups } = useGroups();

  const [search, setSearch] = useState('');
  const [sortKey, setSortKey] = useState<GroupSortKey>('name');
  const [sortDirection, setSortDirection] = useState<SortDirection>('asc');
  // The edited group stays set while the dialog closes, so its form doesn't
  // flip to "new group" during the exit animation.
  const [dialogOpen, setDialogOpen] = useState(false);
  const [editingGroup, setEditingGroup] = useState<Group | null>(null);
  const [error, setError] = useState<string | null>(null);
  const [selected, setSelected] = useState<Set<string>>(new Set());

  const visibleGroups = useMemo(
    () => sortGroups(filterGroups(groups, search), sortKey, sortDirection),
    [groups, search, sortKey, sortDirection],
  );

  const onSort = (key: GroupSortKey) => {
    if (key === sortKey) {
      setSortDirection((d) => (d === 'asc' ? 'desc' : 'asc'));
    } else {
      setSortKey(key);
      // Newest first is the useful default for dates.
      setSortDirection(key === 'createdAt' ? 'desc' : 'asc');
    }
  };

  const openDialog = (group: Group | null) => {
    setEditingGroup(group);
    setDialogOpen(true);
  };

  const onSubmit = async ({ name, ldapGroupDn, oidcGroupClaim, perms }: GroupFormValues) => {
    const input = { name, ldapGroupDn, oidcGroupClaim, ...perms };
    if (editingGroup) {
      await api.updateGroup(editingGroup.id, input);
    } else {
      await api.createGroup(input);
    }
    await reloadGroups();
  };

  const onDelete = async (g: Group) => {
    const ok = await confirm({
      title: t('groups.deleteGroupTitle'),
      message: t('groups.deleteGroupMessage', { name: g.name }),
      confirmLabel: t('common.delete'),
      destructive: true,
    });
    if (!ok) return;
    setError(null);
    try {
      await api.deleteGroup(g.id);
      await reloadGroups();
    } catch (err) {
      setError(err instanceof Error ? err.message : String(err));
    }
  };

  const toggleOne = (id: string, checked: boolean) => {
    setSelected((prev) => {
      const next = new Set(prev);
      if (checked) next.add(id);
      else next.delete(id);
      return next;
    });
  };

  const toggleAll = (checked: boolean) => {
    setSelected(checked ? new Set(visibleGroups.map((g) => g.id)) : new Set());
  };

  const onBulkDelete = async () => {
    const ids = [...selected];
    if (ids.length === 0) return;
    const ok = await confirm({
      title: t('groups.deleteGroupsTitle'),
      message: t('groups.deleteGroupsMessage', { count: ids.length }),
      confirmLabel: t('common.delete'),
      destructive: true,
    });
    if (!ok) return;
    setError(null);
    const failed: string[] = [];
    for (const id of ids) {
      try {
        await api.deleteGroup(id);
      } catch {
        failed.push(id);
      }
    }
    setSelected(new Set());
    await reloadGroups();
    if (failed.length > 0) {
      setError(t('groups.failedToDeleteCount', { count: failed.length }));
    }
  };

  return (
    <Box sx={{ overflow: 'hidden', display: 'flex', flexDirection: 'column', gap: 2, flexGrow: 1 }}>
      <div className="users-toolbar">
        <TextField
          label={t('groups.searchLabel')}
          size="small"
          value={search}
          onChange={(e) => setSearch(e.target.value)}
        />
        <Box sx={{ display: 'flex', gap: 2 }}>
          {selected.size > 0 && (
            <Button
              variant="outlined"
              color="error"
              startIcon={<DeleteIcon />}
              onClick={() => void onBulkDelete()}
            >
              {t('groups.deleteSelected', { count: selected.size })}
            </Button>
          )}
          <Button variant="contained" startIcon={<GroupAddIcon />} onClick={() => openDialog(null)}>
            {t('groups.newGroup')}
          </Button>
        </Box>
      </div>
      <ErrorBanner message={error} />
      <GroupsListCard
        groups={visibleGroups}
        totalCount={groups.length}
        selected={selected}
        onToggleOne={toggleOne}
        onToggleAll={toggleAll}
        sortKey={sortKey}
        sortDirection={sortDirection}
        onSort={onSort}
        onEdit={openDialog}
        onDelete={(g) => void onDelete(g)}
      />
      <GroupDialog
        open={dialogOpen}
        group={editingGroup}
        onClose={() => setDialogOpen(false)}
        onSubmit={onSubmit}
      />
    </Box>
  );
}
