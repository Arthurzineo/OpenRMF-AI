import {
  useCallback,
  useEffect,
  useMemo,
  useState,
  type FormEvent,
} from 'react';
import {
  Link,
  useNavigate,
  useParams,
  useSearchParams,
} from 'react-router-dom';

import { ErrorPanel } from '../components/feedback/ErrorPanel';
import { Skeleton } from '../components/feedback/Skeleton';
import { useToast } from '../components/feedback/ToastContext';
import { ApiError, apiClient } from '../lib/apiClient';
import { ActionMeasurementCreate, ActionRiskEdit, useCan } from '../lib/rbac';

type SeverityLabel = 'critical' | 'high' | 'medium' | 'low';
type SelectLevel = 'low' | 'medium' | 'high';

interface Risk {
  id: string;
  title: string;
  description: string | null;
  category: string;
  cause: string | null;
  consequence: string | null;
  impact: number | null;
  probability: number | null;
  severity?: number | null;
  severity_label?: SeverityLabel | '';
  owner_user_id: string | null;
  status: string;
}

interface Measurement {
  id: string;
  risk_id: string;
  inherent_impact: number | null;
  inherent_probability: number | null;
  inherent_score?: number | null;
  residual_impact: number | null;
  residual_probability: number | null;
  residual_score?: number | null;
  confidence_level: SelectLevel | null;
  detectability: SelectLevel | null;
  existing_controls: string | null;
  notes: string | null;
  measured_by: string | null;
  created_at: string;
  updated_at: string;
}

interface MeasureForm {
  inherent_enabled: boolean;
  residual_enabled: boolean;
  inherent_impact: number;
  inherent_probability: number;
  residual_impact: number;
  residual_probability: number;
  confidence_level: SelectLevel;
  detectability: SelectLevel;
  existing_controls: string;
  notes: string;
}

interface ScoreResult {
  score: number;
  label: SeverityLabel;
}

const initialForm: MeasureForm = {
  inherent_enabled: true,
  residual_enabled: true,
  inherent_impact: 3,
  inherent_probability: 3,
  residual_impact: 3,
  residual_probability: 3,
  confidence_level: 'medium',
  detectability: 'medium',
  existing_controls: '',
  notes: '',
};

const numericFields = [
  {
    name: 'inherent_impact',
    title: 'Inherent impact',
    help: 'Impact before current controls.',
  },
  {
    name: 'inherent_probability',
    title: 'Inherent probability',
    help: 'Probability before current controls.',
  },
  {
    name: 'residual_impact',
    title: 'Residual impact',
    help: 'Impact after existing controls.',
  },
  {
    name: 'residual_probability',
    title: 'Residual probability',
    help: 'Probability after existing controls.',
  },
] as const;

const levelLabels: Record<SelectLevel, string> = {
  low: 'Low',
  medium: 'Medium',
  high: 'High',
};

const severityLabels: Record<SeverityLabel, string> = {
  critical: 'Critical',
  high: 'High',
  medium: 'Medium',
  low: 'Low',
};

const severityBadgeClass: Record<SeverityLabel, string> = {
  critical: 'crit',
  high: 'high',
  medium: 'med',
  low: 'low',
};

function toApiError(error: unknown) {
  if (error instanceof ApiError) {
    return error;
  }

  return new ApiError({
    code: 'MEASURE_UNAVAILABLE',
    message:
      error instanceof Error
        ? error.message
        : 'Could not load the measurement.',
    status: 0,
  });
}

function severityLabel(score: number): SeverityLabel {
  if (score >= 17) {
    return 'critical';
  }

  if (score >= 10) {
    return 'high';
  }

  if (score >= 5) {
    return 'medium';
  }

  return 'low';
}

function computeScore(impact: number, probability: number): ScoreResult {
  const score = impact * probability;
  return {
    score,
    label: severityLabel(score),
  };
}

function optionalString(value: string) {
  return value.trim() || null;
}

function toPayload(form: MeasureForm, editing: boolean) {
  return {
    ...(form.inherent_enabled
      ? {
          inherent_impact: form.inherent_impact,
          inherent_probability: form.inherent_probability,
        }
      : {}),
    ...(form.residual_enabled
      ? {
          residual_impact: form.residual_impact,
          residual_probability: form.residual_probability,
        }
      : {}),
    confidence_level: form.confidence_level,
    detectability: form.detectability,
    existing_controls: editing
      ? form.existing_controls.trim()
      : optionalString(form.existing_controls),
    notes: editing ? form.notes.trim() : optionalString(form.notes),
  };
}

function measurementToForm(item: Measurement): MeasureForm {
  return {
    inherent_enabled:
      item.inherent_impact != null && item.inherent_probability != null,
    residual_enabled:
      item.residual_impact != null && item.residual_probability != null,
    inherent_impact: item.inherent_impact ?? 3,
    inherent_probability: item.inherent_probability ?? 3,
    residual_impact: item.residual_impact ?? 3,
    residual_probability: item.residual_probability ?? 3,
    confidence_level: item.confidence_level ?? 'medium',
    detectability: item.detectability ?? 'medium',
    existing_controls: item.existing_controls ?? '',
    notes: item.notes ?? '',
  };
}

function badgeLabel(value: string | null | undefined) {
  return value ? value.replaceAll('_', ' ') : 'Not set';
}

export function MeasurePage() {
  const { id } = useParams<{ id: string }>();
  const [searchParams] = useSearchParams();
  const measurementId = searchParams.get('measurement_id');
  const navigate = useNavigate();
  const toast = useToast();
  const canCreateMeasurement = useCan(ActionMeasurementCreate);
  const canEditMeasurement = useCan(ActionRiskEdit);
  const canModifyMeasurement = measurementId
    ? canEditMeasurement
    : canCreateMeasurement;
  const riskId = id ?? '';
  const [risk, setRisk] = useState<Risk | null>(null);
  const [form, setForm] = useState<MeasureForm>(initialForm);
  const [existingScoreGroups, setExistingScoreGroups] = useState({
    inherent: false,
    residual: false,
  });
  const [loading, setLoading] = useState(true);
  const [error, setError] = useState<ApiError | null>(null);
  const [saving, setSaving] = useState(false);

  const liveScores = useMemo(
    () => ({
      inherent: form.inherent_enabled
        ? computeScore(form.inherent_impact, form.inherent_probability)
        : null,
      residual: form.residual_enabled
        ? computeScore(form.residual_impact, form.residual_probability)
        : null,
    }),
    [
      form.inherent_impact,
      form.inherent_probability,
      form.inherent_enabled,
      form.residual_impact,
      form.residual_probability,
      form.residual_enabled,
    ],
  );

  const loadRisk = useCallback(async () => {
    if (!riskId) {
      setError(
        new ApiError({
          code: 'RISK_ID_REQUIRED',
          message: 'Invalid risk.',
          status: 0,
        }),
      );
      setLoading(false);
      return;
    }

    setLoading(true);
    setError(null);

    try {
      const loadedRisk = await apiClient.get<Risk>(`/risks/${riskId}`);
      if (measurementId) {
        const loadedMeasurement = await apiClient.get<Measurement>(
          `/measurements/${measurementId}`,
        );
        if (!loadedMeasurement || loadedMeasurement.risk_id !== riskId) {
          throw new ApiError({
            code: 'MEASUREMENT_RISK_MISMATCH',
            message: 'Measurement does not belong to this risk.',
            status: 404,
          });
        }
        setForm(measurementToForm(loadedMeasurement));
        setExistingScoreGroups({
          inherent:
            loadedMeasurement.inherent_impact != null &&
            loadedMeasurement.inherent_probability != null,
          residual:
            loadedMeasurement.residual_impact != null &&
            loadedMeasurement.residual_probability != null,
        });
      }
      setRisk(loadedRisk);
    } catch (incomingError) {
      setError(toApiError(incomingError));
    } finally {
      setLoading(false);
    }
  }, [riskId, measurementId]);

  useEffect(() => {
    const timeoutId = window.setTimeout(() => {
      void loadRisk();
    }, 0);

    return () => window.clearTimeout(timeoutId);
  }, [loadRisk]);

  async function submitForm(event: FormEvent<HTMLFormElement>) {
    event.preventDefault();

    if (!canModifyMeasurement || !riskId || saving) {
      return;
    }

    setSaving(true);

    try {
      if (measurementId) {
        await apiClient.put<Measurement>(
          `/measurements/${measurementId}`,
          toPayload(form, true),
        );
      } else {
        await apiClient.post<Measurement>(
          `/risks/${riskId}/measurements/`,
          toPayload(form, false),
        );
      }
      toast.info(measurementId ? 'Measurement updated' : 'Measurement created');
      navigate(`/risks/${riskId}`, { state: { refetchRisk: true } });
    } catch (incomingError) {
      toast.error(incomingError as ApiError | Error);
    } finally {
      setSaving(false);
    }
  }

  if (loading) {
    return (
      <section className="measure-page">
        <section className="card measure-loading">
          <Skeleton variant="text" className="measure-skeleton-title" />
          <Skeleton className="measure-skeleton-block" />
        </section>
      </section>
    );
  }

  if (error) {
    return <ErrorPanel error={error} onRetry={loadRisk} />;
  }

  if (!canModifyMeasurement) {
    return (
      <section className="card measure-empty">
        <p className="label">Measurement</p>
        <h1 className="h1">
          Measurement {measurementId ? 'editing' : 'creation'} is not available
          for your role.
        </h1>
      </section>
    );
  }

  if (!risk) {
    return (
      <section className="card measure-empty">
        <p className="label">Measurement</p>
        <h1 className="h1">Risk not found.</h1>
      </section>
    );
  }

  const liveRiskScore = liveScores.residual ?? liveScores.inherent;

  return (
    <section className="measure-page">
      <header className="measure-header">
        <div>
          <p className="label">Measurement</p>
          <h1 className="h1">{risk.title}</h1>
          <p className="muted measure-subtitle">
            Severity mirrors the backend formula: score = impact x probability.
            Risk severity uses residual score when residual impact and
            probability are present, otherwise inherent score.
          </p>
          <p className="muted measure-subtitle" role="note">
            This risk score is not a TEVV or model validation result. Dataset,
            context, metrics, thresholds, limitations and test evidence need a
            separate assessment before a go/no-go decision.
          </p>
        </div>
        <Link className="btn gh" to={`/risks/${risk.id}`}>
          Back to detail
        </Link>
      </header>

      <div className="measure-layout">
        <aside className="card measure-score-card" aria-label="Live score">
          <p className="label">Live score</p>
          <div className="measure-score-value">
            <span>{liveRiskScore?.score ?? '—'}</span>
            {liveRiskScore ? (
              <span
                className={`bdg ${severityBadgeClass[liveRiskScore.label]}`}
              >
                {severityLabels[liveRiskScore.label]}
              </span>
            ) : (
              <span className="bdg">Not scored</span>
            )}
          </div>
          <div className="measure-score-grid">
            <div>
              <span className="label">Inherent</span>
              <strong>{liveScores.inherent?.score ?? '—'}</strong>
              {liveScores.inherent ? (
                <span
                  className={`bdg ${severityBadgeClass[liveScores.inherent.label]}`}
                >
                  {severityLabels[liveScores.inherent.label]}
                </span>
              ) : null}
            </div>
            <div>
              <span className="label">Residual</span>
              <strong>{liveScores.residual?.score ?? '—'}</strong>
              {liveScores.residual ? (
                <span
                  className={`bdg ${severityBadgeClass[liveScores.residual.label]}`}
                >
                  {severityLabels[liveScores.residual.label]}
                </span>
              ) : null}
            </div>
          </div>
          <div className="measure-risk-context">
            <p>
              <span className="label">Category</span>
              {badgeLabel(risk.category)}
            </p>
            <p>
              <span className="label">Status</span>
              {badgeLabel(risk.status)}
            </p>
            <p>
              <span className="label">Owner</span>
              {risk.owner_user_id
                ? risk.owner_user_id.slice(0, 8)
                : 'Unassigned'}
            </p>
          </div>
        </aside>

        <form
          className="card measure-form"
          onSubmit={(event) => void submitForm(event)}
        >
          <div className="measure-form-head">
            <div>
              <p className="label">Risk scoring inputs</p>
              <h2 className="h2">
                {measurementId
                  ? 'Edit risk measurement'
                  : 'Create risk measurement'}
              </h2>
            </div>
          </div>

          {measurementId ? (
            <div className="drawer-grid">
              <label>
                <input
                  type="checkbox"
                  checked={form.inherent_enabled}
                  disabled={existingScoreGroups.inherent}
                  onChange={(event) =>
                    setForm((current) => ({
                      ...current,
                      inherent_enabled: event.target.checked,
                    }))
                  }
                />{' '}
                Inherent score inputs
              </label>
              <label>
                <input
                  type="checkbox"
                  checked={form.residual_enabled}
                  disabled={existingScoreGroups.residual}
                  onChange={(event) =>
                    setForm((current) => ({
                      ...current,
                      residual_enabled: event.target.checked,
                    }))
                  }
                />{' '}
                Residual score inputs
              </label>
            </div>
          ) : null}
          {measurementId ? (
            <p className="muted" role="note">
              Existing score inputs cannot be removed by editing. Delete the
              measurement to remove its score and linked evidence.
            </p>
          ) : null}

          <div className="measure-slider-grid">
            {numericFields.map((field) => (
              <label
                className="measure-slider-field"
                htmlFor={`measure-${field.name}`}
                key={field.name}
              >
                <span className="measure-slider-label">
                  <span>
                    <strong>{field.title}</strong>
                    <small>{field.help}</small>
                  </span>
                  <span className={`bdg ${valueBadgeClass(form[field.name])}`}>
                    {(
                      field.name.startsWith('inherent')
                        ? form.inherent_enabled
                        : form.residual_enabled
                    )
                      ? `${form[field.name]} / 5 - ${valueLevelLabel(form[field.name])}`
                      : 'Not set'}
                  </span>
                </span>
                <input
                  className="measure-range"
                  id={`measure-${field.name}`}
                  max={5}
                  min={1}
                  type="range"
                  disabled={
                    field.name.startsWith('inherent')
                      ? !form.inherent_enabled
                      : !form.residual_enabled
                  }
                  value={form[field.name]}
                  onChange={(event) =>
                    setForm((current) => ({
                      ...current,
                      [field.name]: Number(event.target.value),
                    }))
                  }
                />
              </label>
            ))}
          </div>

          <div className="drawer-grid">
            <label className="drawer-field">
              <span>Confidence level</span>
              <select
                className="inp"
                value={form.confidence_level}
                onChange={(event) =>
                  setForm((current) => ({
                    ...current,
                    confidence_level: event.target.value as SelectLevel,
                  }))
                }
              >
                {Object.entries(levelLabels).map(([value, label]) => (
                  <option value={value} key={value}>
                    {label}
                  </option>
                ))}
              </select>
            </label>

            <label className="drawer-field">
              <span>Detectability</span>
              <select
                className="inp"
                value={form.detectability}
                onChange={(event) =>
                  setForm((current) => ({
                    ...current,
                    detectability: event.target.value as SelectLevel,
                  }))
                }
              >
                {Object.entries(levelLabels).map(([value, label]) => (
                  <option value={value} key={value}>
                    {label}
                  </option>
                ))}
              </select>
            </label>
          </div>

          <label className="drawer-field">
            <span>Existing controls</span>
            <textarea
              className="inp measure-textarea"
              value={form.existing_controls}
              onChange={(event) =>
                setForm((current) => ({
                  ...current,
                  existing_controls: event.target.value,
                }))
              }
            />
          </label>

          <label className="drawer-field">
            <span>Notes</span>
            <textarea
              className="inp measure-textarea"
              value={form.notes}
              onChange={(event) =>
                setForm((current) => ({
                  ...current,
                  notes: event.target.value,
                }))
              }
            />
          </label>

          <div className="drawer-actions">
            <Link className="btn gh" to={`/risks/${risk.id}`}>
              Cancel
            </Link>
            <button className="btn acc" type="submit" disabled={saving}>
              {saving ? 'Saving...' : 'Save measurement'}
            </button>
          </div>
        </form>
      </div>
    </section>
  );
}

function valueBadgeClass(value: number) {
  if (value >= 5) {
    return 'crit';
  }

  if (value >= 4) {
    return 'high';
  }

  if (value >= 3) {
    return 'med';
  }

  return 'low';
}

function valueLevelLabel(value: number) {
  if (value >= 5) {
    return 'Very high';
  }

  if (value >= 4) {
    return 'High';
  }

  if (value >= 3) {
    return 'Medium';
  }

  if (value >= 2) {
    return 'Low';
  }

  return 'Very low';
}
