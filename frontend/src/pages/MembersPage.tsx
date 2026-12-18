import { useCallback, useEffect, useState, type FormEvent } from 'react';

import { ErrorPanel } from '../components/feedback/ErrorPanel';
import { SkeletonTable } from '../components/feedback/Skeleton';
import { useToast } from '../components/feedback/ToastContext';
import { useAuth } from '../context/AuthContext';
import { useOrganization } from '../context/OrganizationContext';
import { ApiError, apiClient } from '../lib/apiClient';
import { ROLES, RoleAdmin, type Role } from '../lib/rbac';
import { invalidateOrgMembers } from '../lib/useOrgMembers';

interface Member {
  user_id: string;
  name: string;
  email: string;
  role: Role;
}

interface MemberFormState {
  email: string;
  name: string;
  password: string;
  role: Role;
}

const emptyForm: MemberFormState = {
  email: '',
  name: '',
  password: '',
  role: 'auditor',
};

const roleLabels: Record<Role, string> = {
  admin: 'Admin',
  ai_governance_manager: 'AI Governance Manager',
  risk_analyst: 'Risk Analyst',
  project_owner: 'Project Owner',
  auditor: 'Auditor',
};

function toApiError(error: unknown) {
  if (error instanceof ApiError) {
    return error;
  }

  return new ApiError({
    code: 'MEMBERS_UNAVAILABLE',
    message:
      error instanceof Error
        ? error.message
        : 'Could not load organization members.',
    status: 0,
  });
}

function memberErrorMessage(error: unknown) {
  if (error instanceof ApiError) {
    if (error.status === 403) {
      return 'Only organization admins can manage members.';
    }
    if (error.status === 409) {
      return 'This user is already a member of the organization.';
    }
    if (error.status === 422) {
      return error.message || 'Check the member fields and try again.';
    }
    return error.message;
  }

  return error instanceof Error
    ? error.message
    : 'Could not update organization members.';
}

export function MembersPage() {
  const { loading: authLoading } = useAuth();
  const { activeOrg } = useOrganization();
  const toast = useToast();
  const [members, setMembers] = useState<Member[]>([]);
  const [loading, setLoading] = useState(true);
  const [error, setError] = useState<ApiError | null>(null);
  const [formOpen, setFormOpen] = useState(false);
  const [form, setForm] = useState<MemberFormState>(emptyForm);
  const [saving, setSaving] = useState(false);

  const isAdmin = activeOrg?.role === RoleAdmin;

  const loadMembers = useCallback(async () => {
    if (!isAdmin) {
      setMembers([]);
      setLoading(false);
      setError(null);
      return;
    }

    setLoading(true);
    setError(null);
    try {
      const response = await apiClient.get<Member[]>('/organization/members');
      setMembers(response ?? []);
    } catch (incomingError) {
      setError(toApiError(incomingError));
    } finally {
      setLoading(false);
    }
  }, [isAdmin]);

  useEffect(() => {
    const timeoutId = window.setTimeout(() => {
      void loadMembers();
    }, 0);

    return () => window.clearTimeout(timeoutId);
  }, [loadMembers]);

  async function refreshMembers() {
    invalidateOrgMembers(activeOrg?.id);
    await loadMembers();
  }

  async function submitMember(event: FormEvent<HTMLFormElement>) {
    event.preventDefault();
    if (!isAdmin || saving) {
      return;
    }

    setSaving(true);
    try {
      await apiClient.post<Member>('/organization/members', {
        email: form.email.trim(),
        name: form.name.trim(),
        password: form.password,
        role: form.role,
      });
      toast.info('Member added');
      setForm(emptyForm);
      setFormOpen(false);
      await refreshMembers();
    } catch (incomingError) {
      toast.error(memberErrorMessage(incomingError));
    } finally {
      setSaving(false);
    }
  }

  async function updateRole(member: Member, role: Role) {
    if (!isAdmin || role === member.role) {
      return;
    }

    try {
      await apiClient.patch<Member>(`/organization/members/${member.user_id}`, {
        role,
      });
      toast.info('Member role updated');
      await refreshMembers();
    } catch (incomingError) {
      toast.error(memberErrorMessage(incomingError));
    }
  }

  async function removeMember(member: Member) {
    if (!isAdmin) {
      return;
    }

    const confirmed = window.confirm(
      `Remove ${member.name || member.email} from this organization? This permanently removes this membership. Records owned by this user will show "Former member". This cannot be undone.`,
    );
    if (!confirmed) {
      return;
    }

    try {
      await apiClient.delete(`/organization/members/${member.user_id}`);
      toast.info('Member removed');
      await refreshMembers();
    } catch (incomingError) {
      toast.error(memberErrorMessage(incomingError));
    }
  }

  if (authLoading) {
    return <SkeletonTable rows={4} />;
  }

  if (!isAdmin) {
    return (
      <section
        className="card members-denied"
        aria-label="Members access denied"
        role="region"
      >
        <p className="label">Organization</p>
        <h1 className="h1">Members</h1>
        <p className="muted">Only organization admins can manage members.</p>
      </section>
    );
  }

  if (loading) {
    return <SkeletonTable rows={4} />;
  }

  if (error) {
    return <ErrorPanel error={error} onRetry={loadMembers} />;
  }

  return (
    <section className="members-page">
      <header className="members-header">
        <div>
          <p className="label">Organization</p>
          <h1 className="h1">Members</h1>
          <p className="muted">Manage organization users and RBAC roles.</p>
        </div>
        <button
          className="btn acc"
          type="button"
          onClick={() => setFormOpen(true)}
        >
          Add member
        </button>
      </header>

      <section className="card members-card" aria-label="Organization members">
        <table className="tbl">
          <thead>
            <tr>
              <th>Name</th>
              <th>Email</th>
              <th>Role</th>
              <th></th>
            </tr>
          </thead>
          <tbody>
            {members.map((member) => (
              <tr key={member.user_id}>
                <td>{member.name}</td>
                <td>{member.email}</td>
                <td>
                  <select
                    aria-label={`Role for ${member.email}`}
                    className="inp members-role-select"
                    value={member.role}
                    onChange={(event) =>
                      void updateRole(member, event.target.value as Role)
                    }
                  >
                    {ROLES.map((role) => (
                      <option key={role} value={role}>
                        {roleLabels[role]}
                      </option>
                    ))}
                  </select>
                </td>
                <td>
                  <button
                    className="btn sm gh danger"
                    type="button"
                    onClick={() => void removeMember(member)}
                  >
                    Remove
                  </button>
                </td>
              </tr>
            ))}
          </tbody>
        </table>
      </section>

      {formOpen ? (
        <div
          className="drawer-overlay"
          role="presentation"
          onMouseDown={() => !saving && setFormOpen(false)}
        >
          <section
            aria-label="Add organization member"
            aria-modal="true"
            className="project-modal card"
            role="dialog"
            onMouseDown={(event) => event.stopPropagation()}
          >
            <form
              className="drawer-form"
              onSubmit={(event) => void submitMember(event)}
            >
              <div className="drawer-head">
                <div>
                  <p className="label">Organization</p>
                  <h2 className="h2">Add member</h2>
                </div>
                <button
                  className="btn sm gh"
                  type="button"
                  onClick={() => setFormOpen(false)}
                  disabled={saving}
                >
                  Close
                </button>
              </div>

              <label className="drawer-field">
                <span>Email</span>
                <input
                  aria-label="Email"
                  className="inp"
                  required
                  type="email"
                  value={form.email}
                  onChange={(event) =>
                    setForm((current) => ({
                      ...current,
                      email: event.target.value,
                    }))
                  }
                />
              </label>

              <label className="drawer-field">
                <span>Role</span>
                <select
                  aria-label="Role"
                  className="inp"
                  value={form.role}
                  onChange={(event) =>
                    setForm((current) => ({
                      ...current,
                      role: event.target.value as Role,
                    }))
                  }
                >
                  {ROLES.map((role) => (
                    <option key={role} value={role}>
                      {roleLabels[role]}
                    </option>
                  ))}
                </select>
              </label>

              <div className="members-provision-note">
                <p className="muted">
                  Name and password are used when the email does not exist yet.
                </p>
              </div>

              <label className="drawer-field">
                <span>Name</span>
                <input
                  aria-label="Name"
                  className="inp"
                  value={form.name}
                  onChange={(event) =>
                    setForm((current) => ({
                      ...current,
                      name: event.target.value,
                    }))
                  }
                />
              </label>

              <label className="drawer-field">
                <span>Password</span>
                <input
                  aria-label="Password"
                  className="inp"
                  type="password"
                  value={form.password}
                  onChange={(event) =>
                    setForm((current) => ({
                      ...current,
                      password: event.target.value,
                    }))
                  }
                />
              </label>

              <div className="drawer-actions">
                <button
                  className="btn gh"
                  type="button"
                  onClick={() => setFormOpen(false)}
                  disabled={saving}
                >
                  Cancel
                </button>
                <button className="btn acc" type="submit" disabled={saving}>
                  {saving ? 'Adding...' : 'Add member'}
                </button>
              </div>
            </form>
          </section>
        </div>
      ) : null}
    </section>
  );
}
