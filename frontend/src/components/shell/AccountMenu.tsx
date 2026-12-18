import { useRef, useState } from 'react';
import { useAuth } from '../../context/AuthContext';
import { apiClient } from '../../lib/apiClient';

export function AccountMenu() {
  const { user, logout } = useAuth();
  const dialog = useRef<HTMLDialogElement>(null);
  const [busy, setBusy] = useState(false);
  const [message, setMessage] = useState('');
  const [code, setCode] = useState('');
  if (!user) return null;
  async function accountAction(action: 'send' | 'confirm' | 'logout-all') {
    setBusy(true);
    setMessage('');
    try {
      if (action === 'logout-all') {
        await apiClient.post('/auth/logout-all');
        logout();
      } else if (action === 'send') {
        await apiClient.post('/auth/verification/send');
        setMessage('Check your email. Your code expires in 15 minutes.');
      } else {
        await apiClient.post('/auth/verification/confirm', {
          code: code.trim(),
        });
        window.location.reload();
      }
    } catch {
      setMessage(
        action === 'send'
          ? 'Unable to send a code. Wait a minute and retry.'
          : action === 'confirm'
            ? 'Could not verify email. Check the code and try again.'
            : 'Could not revoke sessions. Please retry.',
      );
    } finally {
      setBusy(false);
    }
  }
  return (
    <>
      <button
        className="btn sm"
        type="button"
        aria-label="Account settings"
        onClick={() => dialog.current?.showModal()}
      >
        {user.name.slice(0, 1).toUpperCase()}
      </button>
      <dialog
        ref={dialog}
        className="account-dialog card"
        aria-label="Account settings"
        onClose={() => {
          setCode('');
          setMessage('');
        }}
      >
        <div className="drawer-head">
          <h2 className="h2">Account</h2>
          <button
            className="btn sm gh"
            type="button"
            onClick={() => dialog.current?.close()}
          >
            Close
          </button>
        </div>
        <p>
          {user.name} · {user.email}
        </p>
        {user.email_verified ? (
          <p>Email verified</p>
        ) : user.can_verify ? (
          <form
            onSubmit={(e) => {
              e.preventDefault();
              void accountAction('confirm');
            }}
          >
            <button
              disabled={busy}
              className="btn sm"
              type="button"
              onClick={() => void accountAction('send')}
            >
              Send verification code
            </button>
            <label className="drawer-field">
              Email verification code
              <input
                autoComplete="one-time-code"
                required
                className="inp"
                value={code}
                onChange={(e) => setCode(e.target.value)}
              />
            </label>
            <button
              type="submit"
              className="btn sm acc"
              disabled={busy || !code.trim()}
            >
              Verify email
            </button>
          </form>
        ) : null}
        <p role="status">{message}</p>
        <div className="drawer-actions">
          <button
            className="btn sm"
            disabled={busy}
            type="button"
            onClick={logout}
          >
            Log out
          </button>
          <button
            disabled={busy}
            className="btn sm"
            type="button"
            onClick={() => void accountAction('logout-all')}
          >
            Log out everywhere
          </button>
        </div>
      </dialog>
    </>
  );
}
