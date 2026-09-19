import { AuditLogProvider } from './AuditLogContext';
import AuditTabContent from './audit-tab/AuditTabContent';

export default function AuditTab() {
  return (
    <AuditLogProvider>
      <AuditTabContent />
    </AuditLogProvider>
  );
}
