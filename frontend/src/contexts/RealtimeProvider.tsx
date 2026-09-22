import { useEffect, useRef, type ReactNode } from 'react';
import { useQueryClient } from '@tanstack/react-query';
import { RealtimeConnection } from '../api/RealtimeConnection';
import { createRealtimeInvalidator } from '../api/realtimeInvalidation';
import { SessionManager } from '../api/SessionManager';
import { useAuth } from '../hooks/useAuth.ts';

/** Keeps the query cache in step with changes other users (or the sync worker)
 * make, by listening to the server's change notices while signed in. It renders
 * no UI and provides no context; it only has to be mounted inside the auth
 * and query providers. */
export function RealtimeProvider({ children }: { children: ReactNode }) {
  const { isAuthenticated, token } = useAuth();
  const queryClient = useQueryClient();
  // Survives reconnects (and the re-runs below), so the first connection of a
  // session doesn't refetch data that was just loaded.
  const hasConnected = useRef(false);

  useEffect(() => {
    if (!isAuthenticated) {
      hasConnected.current = false;
      return;
    }

    const invalidator = createRealtimeInvalidator(queryClient);
    const connection = new RealtimeConnection({
      getToken: () => SessionManager.getToken(),
      onMessage: invalidator.handle,
      onOpen: () => {
        // Notices sent while the socket was down are gone for good.
        if (hasConnected.current) invalidator.invalidateAll();
        hasConnected.current = true;
      },
    });
    connection.start();

    return () => {
      connection.stop();
      invalidator.dispose();
    };
    // `token` isn't read here, but a renewed one must reconnect: the server
    // authenticates only when the socket opens, so this re-checks the session.
  }, [isAuthenticated, token, queryClient]);

  return children;
}
