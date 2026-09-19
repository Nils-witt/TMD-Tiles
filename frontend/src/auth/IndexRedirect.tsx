import { Navigate } from 'react-router-dom';
import { useAuth } from './useAuth';

export default function IndexRedirect() {
  const { isAuthenticated } = useAuth();
  return <Navigate to={isAuthenticated ? '/ui' : '/ui/login'} replace />;
}
