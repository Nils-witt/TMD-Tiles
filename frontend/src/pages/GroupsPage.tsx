import { useMemo, useState } from 'react';
import { Box, Button, TextField } from '@mui/material';
import GroupAddIcon from '@mui/icons-material/GroupAdd';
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
      title: 'Delete group',
      message: `Delete group "${g.name}"?`,
      confirmLabel: 'Delete',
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

  return (
    <Box>
      <div className="users-toolbar">
        <TextField
          label="Search groups"
          size="small"
          value={search}
          onChange={(e) => setSearch(e.target.value)}
        />
        <Button variant="contained" startIcon={<GroupAddIcon />} onClick={() => openDialog(null)}>
          New group
        </Button>
      </div>
      <ErrorBanner message={error} />
      <GroupsListCard
        groups={visibleGroups}
        totalCount={groups.length}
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
