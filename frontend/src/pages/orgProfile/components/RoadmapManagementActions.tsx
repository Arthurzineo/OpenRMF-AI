import {
  ManagementActionForm,
  type ManagementActionResponse,
} from '../../../components/ManagementActionForm';
import { formatOwnerName } from '../../../lib/owners';
import { formatDueDate, formatStatus } from '../orgProfileModel';

interface RoadmapManagementActionsProps {
  actionFormOpen: boolean;
  actions: ManagementActionResponse[];
  canManageActions: boolean;
  editingAction: ManagementActionResponse | null;
  itemId: string;
  loading: boolean;
  ownerNamesById: Map<string, string>;
  error: Error | null;
  fetchActions: (itemId: string) => Promise<void>;
  setActionFormOpen: (open: boolean) => void;
  setEditingAction: (action: ManagementActionResponse | null) => void;
}

export function RoadmapManagementActions({
  actionFormOpen,
  actions,
  canManageActions,
  editingAction,
  itemId,
  loading,
  ownerNamesById,
  error,
  fetchActions,
  setActionFormOpen,
  setEditingAction,
}: RoadmapManagementActionsProps) {
  return (
    <>
      <section className="org-profile-roadmap-actions-section">
        <div className="org-profile-roadmap-actions-head">
          <div>
            <p className="label">Treatment actions</p>
            <h3 className="h3">Linked to this profile item</h3>
          </div>
          <div className="org-profile-roadmap-actions-head-actions">
            <button
              className="btn sm gh"
              type="button"
              disabled={loading}
              onClick={() => void fetchActions(itemId)}
            >
              Refresh
            </button>
            {canManageActions ? (
              <button
                className="btn sm"
                type="button"
                onClick={() => setActionFormOpen(true)}
              >
                New treatment action
              </button>
            ) : null}
          </div>
        </div>

        {loading ? (
          <p className="muted org-profile-roadmap-actions-empty">
            Loading treatment actions...
          </p>
        ) : null}
        {!loading && error ? (
          <div className="org-profile-roadmap-actions-error">
            <p className="muted">Could not load treatment actions.</p>
            <button
              className="btn sm"
              type="button"
              onClick={() => void fetchActions(itemId)}
            >
              Try again
            </button>
          </div>
        ) : null}
        {!loading && !error && actions.length === 0 ? (
          <p className="muted org-profile-roadmap-actions-empty">
            No treatment actions linked yet.
          </p>
        ) : null}
        {!loading && !error && actions.length > 0 ? (
          <ul className="org-profile-roadmap-actions-list">
            {actions.map((action) => (
              <li className="org-profile-roadmap-action-item" key={action.id}>
                <div className="evidence-title-cell">
                  <strong>{action.title}</strong>
                  {action.description ? (
                    <span className="muted">{action.description}</span>
                  ) : null}
                </div>
                <div className="org-profile-roadmap-action-meta">
                  <span className="bdg">{formatStatus(action.status)}</span>
                  <span>
                    {formatOwnerName(action.owner_user_id, ownerNamesById)}
                  </span>
                  <span>{formatDueDate(action.due_date)}</span>
                  {canManageActions ? (
                    <button
                      className="btn sm gh"
                      type="button"
                      onClick={() => setEditingAction(action)}
                    >
                      Edit
                    </button>
                  ) : null}
                </div>
              </li>
            ))}
          </ul>
        ) : null}
      </section>
      {actionFormOpen ? (
        <ManagementActionForm
          target={{ profile_item_id: itemId }}
          onClose={() => setActionFormOpen(false)}
          onCreated={async () => {
            setActionFormOpen(false);
            await fetchActions(itemId);
          }}
        />
      ) : null}
      {editingAction ? (
        <ManagementActionForm
          mode="edit"
          action={editingAction}
          onClose={() => setEditingAction(null)}
          onDeleted={async () => {
            setEditingAction(null);
            await fetchActions(itemId);
          }}
          onUpdated={async () => {
            setEditingAction(null);
            await fetchActions(itemId);
          }}
        />
      ) : null}
    </>
  );
}
