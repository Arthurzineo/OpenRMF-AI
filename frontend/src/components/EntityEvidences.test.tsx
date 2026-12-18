import {
  fireEvent,
  render,
  screen,
  waitFor,
  within,
} from '@testing-library/react';
import { beforeEach, describe, expect, it, vi } from 'vitest';

import { ToastProvider } from './feedback/ToastContext';
import { EntityEvidences } from './EntityEvidences';

const apiClientMocks = vi.hoisted(() => ({
  get: vi.fn(),
  post: vi.fn(),
}));

const rbacState = vi.hoisted(() => ({
  canRead: true,
  canUpload: true,
}));

vi.mock('../lib/apiClient', async (importOriginal) => {
  const actual = await importOriginal<typeof import('../lib/apiClient')>();

  return {
    ...actual,
    apiClient: {
      ...actual.apiClient,
      get: apiClientMocks.get,
      post: apiClientMocks.post,
    },
  };
});

vi.mock('../lib/rbac', async (importOriginal) => {
  const actual = await importOriginal<typeof import('../lib/rbac')>();

  return {
    ...actual,
    useCan: (action: string) => {
      if (action === actual.ActionEvidenceRead) {
        return rbacState.canRead;
      }
      if (action === actual.ActionEvidenceUpload) {
        return rbacState.canUpload;
      }
      return false;
    },
  };
});

const fileEvidence = {
  id: 'evidence-1',
  related_entity_type: 'risk',
  related_entity_id: 'risk-1',
  evidence_type: 'document',
  file_name: 'model-card.pdf',
  mime_type: 'application/pdf',
  file_size_bytes: 128,
  url: null,
  description: 'Signed model card',
  review_status: 'pending',
  created_at: '2026-05-20T12:00:00Z',
};

const urlEvidence = {
  ...fileEvidence,
  id: 'evidence-2',
  evidence_type: 'link',
  file_name: 'Control evidence',
  url: 'https://example.test/evidence',
  description: 'External control record',
};

describe('EntityEvidences', () => {
  beforeEach(() => {
    apiClientMocks.get.mockReset();
    apiClientMocks.post.mockReset();
    rbacState.canRead = true;
    rbacState.canUpload = true;
  });

  it('lists evidences and attaches a file with the entity relationship', async () => {
    apiClientMocks.get
      .mockResolvedValueOnce([fileEvidence])
      .mockResolvedValueOnce([fileEvidence, urlEvidence]);
    apiClientMocks.post.mockResolvedValueOnce(urlEvidence);

    renderEntityEvidences();

    expect(await screen.findByText('model-card.pdf')).toBeInTheDocument();

    fireEvent.change(screen.getByLabelText('Risk evidences evidence type'), {
      target: { value: 'policy' },
    });
    fireEvent.change(screen.getByLabelText('Risk evidences evidence name'), {
      target: { value: 'Risk policy' },
    });
    fireEvent.change(
      screen.getByLabelText('Risk evidences evidence description'),
      {
        target: { value: 'Risk policy attachment' },
      },
    );
    const file = new File(['pdf-bytes'], 'risk-policy.pdf', {
      type: 'application/pdf',
    });
    fireEvent.change(screen.getByLabelText('Risk evidences evidence file'), {
      target: { files: [file] },
    });
    fireEvent.click(screen.getByRole('button', { name: 'Attach evidence' }));

    await waitFor(() => {
      expect(apiClientMocks.post).toHaveBeenCalledWith(
        '/evidences',
        expect.any(FormData),
      );
    });
    const body = apiClientMocks.post.mock.calls[0][1] as FormData;
    expect(body.get('related_entity_type')).toBe('risk');
    expect(body.get('related_entity_id')).toBe('risk-1');
    expect(body.get('evidence_type')).toBe('policy');
    expect(body.get('name')).toBe('Risk policy');
    expect(body.get('description')).toBe('Risk policy attachment');
    expect(body.get('file')).toBe(file);
    expect(await screen.findByText('Control evidence')).toBeInTheDocument();
  });

  it('attaches URL evidence with the entity relationship', async () => {
    apiClientMocks.get.mockResolvedValueOnce([]);
    apiClientMocks.post.mockResolvedValueOnce(urlEvidence);
    apiClientMocks.get.mockResolvedValueOnce([urlEvidence]);

    renderEntityEvidences();

    await screen.findByText('No evidences linked yet.');
    fireEvent.click(screen.getByRole('tab', { name: 'URL' }));
    fireEvent.change(screen.getByLabelText('Risk evidences evidence name'), {
      target: { value: 'Control evidence' },
    });
    fireEvent.change(screen.getByLabelText('Risk evidences evidence URL'), {
      target: { value: 'https://example.test/evidence' },
    });
    fireEvent.click(screen.getByRole('button', { name: 'Attach evidence' }));

    await waitFor(() => {
      expect(apiClientMocks.post).toHaveBeenCalledWith('/evidences', {
        related_entity_type: 'risk',
        related_entity_id: 'risk-1',
        evidence_type: 'link',
        name: 'Control evidence',
        description: null,
        url: 'https://example.test/evidence',
        valid_until: null,
      });
    });
    expect(await screen.findByText('Control evidence')).toBeInTheDocument();
  });

  it('switches file and URL tabs without reusing an uncontrolled input', async () => {
    apiClientMocks.get.mockResolvedValue([]);
    const consoleError = vi
      .spyOn(console, 'error')
      .mockImplementation(() => {});
    try {
      renderEntityEvidences();
      await screen.findByText('No evidences linked yet.');
      fireEvent.click(screen.getByRole('tab', { name: 'URL' }));
      fireEvent.click(screen.getByRole('tab', { name: 'File' }));
      expect(
        consoleError.mock.calls.map(([message]) => String(message)).join('\n'),
      ).not.toMatch(/uncontrolled input|controlled input/);
    } finally {
      consoleError.mockRestore();
    }
  });

  it('keeps the list visible but hides attach controls without upload permission', async () => {
    rbacState.canUpload = false;
    apiClientMocks.get.mockResolvedValueOnce([fileEvidence]);

    renderEntityEvidences();

    const section = await screen.findByRole('region', {
      name: 'Risk evidences',
    });
    expect(
      await within(section).findByText('model-card.pdf'),
    ).toBeInTheDocument();
    expect(
      within(section).queryByRole('button', { name: 'Attach evidence' }),
    ).not.toBeInTheDocument();
  });
});

function renderEntityEvidences() {
  return render(
    <ToastProvider>
      <EntityEvidences
        entityType="risk"
        entityId="risk-1"
        title="Risk evidences"
      />
    </ToastProvider>,
  );
}
