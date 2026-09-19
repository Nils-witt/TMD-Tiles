import { createContext, useContext } from 'react';

export interface ServerPublicKeyData {
  publicKeyPem: string;
  error: string | null;
}

export const ServerPublicKeyContext = createContext<ServerPublicKeyData | null>(null);

export function useServerPublicKey(): ServerPublicKeyData {
  const ctx = useContext(ServerPublicKeyContext);
  if (!ctx) throw new Error('useServerPublicKey must be used within ServerPublicKeyProvider');
  return ctx;
}
