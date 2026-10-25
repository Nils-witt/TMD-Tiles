import { Link } from 'react-router-dom';
import { Alert, AlertTitle, Button } from '@mui/material';
import { useTranslation } from 'react-i18next';
import { useLocalUsernames } from '../hooks/useLocalUsernames';
import { ROUTES } from '../routes';
import './LocalUsersNotice.scss';

/** Tells admins that local accounts remain, which can no longer sign in and
 * will be removed in a future version, so their data should move to OIDC
 * accounts. Renders nothing for non-admins or once none are left. */
export default function LocalUsersNotice() {
  const { t } = useTranslation();
  const usernames = useLocalUsernames();
  if (usernames.length === 0) return null;
  return (
    <Alert
      severity="warning"
      className="local-users-notice"
      action={
        <Button component={Link} to={ROUTES.users} color="inherit" size="small">
          {t('localUsersNotice.manageUsers')}
        </Button>
      }
    >
      <AlertTitle>{t('localUsersNotice.title', { count: usernames.length })}</AlertTitle>
      {t('localUsersNotice.message', { count: usernames.length, names: usernames.join(', ') })}
    </Alert>
  );
}
