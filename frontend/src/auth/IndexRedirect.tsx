import { Navigate } from 'react-router-dom';
import { useAuth } from './useAuth';
import { ROUTES } from '../routes';

export default function IndexRedirect() {
  const { isAuthenticated } = useAuth();
  return <Navigate to={isAuthenticated ? ROUTES.root : ROUTES.login} replace />;
}
