import { OperationalReview } from '../components/OperationalReview';
import { useMemo, useState, type FormEvent } from 'react';
import { useNavigate, useParams } from 'react-router-dom';

import { useAuth } from '../context/AuthContext';
import { useOrganization } from '../context/OrganizationContext';
import { AuditTrailDrawer } from '../components/audit/AuditTrailDrawer';
import { EntityEvidences } from '../components/EntityEvidences';
import { ErrorPanel } from '../components/feedback/ErrorPanel';
import { SkeletonTable } from '../components/feedback/Skeleton';
import { useToast } from '../components/feedback/ToastContext';
import { RiskForm } from '../components/RiskForm';
import {
  emptyRiskForm,
  riskFormToPayload,
  type RiskFormState,
} from '../lib/riskForm';
import { ApiError, apiClient } from '../lib/apiClient';
import {
  ActionAuditRead,
  ActionGovernanceEdit,
  ActionProjectEditOwn,
  ActionRiskCreate,
  RoleAdmin,
  RoleAIGovernanceManager,
  useCan,
} from '../lib/rbac';
import { GenerateRiskDrawer } from './projectDetail/GenerateRiskDrawer';
import { OverviewTab } from './projectDetail/OverviewTab';
import { ProjectActionsTab } from './projectDetail/ProjectActionsTab';
import { ProjectEditModal } from './projectDetail/ProjectEditModal';
import { ProjectMapTab } from './projectDetail/ProjectMapTab';
import { ProjectRisksTab } from './projectDetail/ProjectRisksTab';
import { SupplierInventory } from './projectDetail/SupplierInventory';
import {
  aiTypeLabels,
  compactId,
  criticalityBadgeClass,
  criticalityLabels,
  emptyGenerateRiskForm,
  emptyMapForm,
  emptyProjectForm,
  mapFormToPayload,
  mapStatusLabels,
  mapTextFields,
  mapToForm,
  projectFormToPayload,
  projectStatusLabels,
  projectToForm,
  statusBadgeClass,
  TABS,
  type GenerateRiskForm,
  type MapAssessment,
  type Project,
  type ProjectDetailTab,
  type ProjectFormState,
  type Risk,
} from './projectDetail/projectDetailTypes';
import { useProjectDetail } from './projectDetail/useProjectDetail';
import { useProjectRisks } from './projectDetail/useProjectRisks';

export function ProjectDetail() {
  const { id } = useParams<{ id: string }>();
  const navigate = useNavigate();
  const toast = useToast();
  const { user } = useAuth();
  const { activeOrg } = useOrganization();
  const canEditMapRole = useCan(ActionProjectEditOwn);
  const canDeleteProject = useCan(ActionProjectEditOwn);
  const canGenerateRisk = useCan(ActionRiskCreate);
  const canReadAudit = useCan(ActionAuditRead);
  const canRetireProject = useCan(ActionGovernanceEdit);
  const projectId = id ?? '';
  const [activeTab, setActiveTab] = useState<ProjectDetailTab>('Overview');
  const [projectEditOpen, setProjectEditOpen] = useState(false);
  const [projectForm, setProjectForm] =
    useState<ProjectFormState>(emptyProjectForm);
  const [savingProject, setSavingProject] = useState(false);
  const [retirementSaving, setRetirementSaving] = useState(false);
  const [savingMap, setSavingMap] = useState(false);
  const [generateOpen, setGenerateOpen] = useState(false);
  const [generateForm, setGenerateForm] = useState<GenerateRiskForm>(
    emptyGenerateRiskForm,
  );
  const [generatingRisk, setGeneratingRisk] = useState(false);
  const [manualRiskOpen, setManualRiskOpen] = useState(false);
  const [manualRiskForm, setManualRiskForm] = useState<RiskFormState>({
    ...emptyRiskForm,
    project_id: projectId,
  });
  const [savingManualRisk, setSavingManualRisk] = useState(false);
  const [deletingProject, setDeletingProject] = useState(false);
  const [auditOpen, setAuditOpen] = useState(false);

  const { actions, actionsLoading, loadActions, loadRisks, risks } =
    useProjectRisks(projectId);
  const {
    error,
    loading,
    loadDetail,
    map,
    mapForm,
    project,
    setMap,
    setMapForm,
    setProject,
  } = useProjectDetail({ loadActions, loadRisks, projectId });
  const canEditMap = canEditMapRole && project?.status !== 'retired';
  const canManageSuppliers =
    canEditMap &&
    (activeOrg?.role === RoleAdmin ||
      activeOrg?.role === RoleAIGovernanceManager ||
      (Boolean(user?.id) && project?.owner_user_id === user?.id));

  const completedMapFields = useMemo(() => {
    const textComplete = mapTextFields.filter(({ name }) =>
      Boolean(mapForm[name]?.trim()),
    ).length;
    return (
      textComplete +
      (mapForm.personal_data ? 1 : 0) +
      (mapForm.sensitive_data ? 1 : 0)
    );
  }, [mapForm]);

  const mapProgress = Math.round(
    (completedMapFields / (mapTextFields.length + 2)) * 100,
  );

  async function startMapAssessment() {
    if (!canEditMap || !projectId) {
      return;
    }

    setSavingMap(true);
    try {
      const created = await apiClient.post<MapAssessment>(
        `/projects/${projectId}/map`,
        mapFormToPayload(emptyMapForm),
      );
      setMap(created);
      setMapForm(created ? mapToForm(created) : emptyMapForm);
      toast.info('Map Assessment started');
    } catch (incomingError) {
      toast.error(incomingError as ApiError | Error);
    } finally {
      setSavingMap(false);
    }
  }

  async function saveMap(event: FormEvent<HTMLFormElement>) {
    event.preventDefault();
    if (!canEditMap || !projectId) {
      return;
    }

    setSavingMap(true);
    try {
      const payload = mapFormToPayload(mapForm);
      const saved = map
        ? await apiClient.put<MapAssessment>(
            `/map-assessments/${map.id}`,
            payload,
          )
        : await apiClient.post<MapAssessment>(
            `/projects/${projectId}/map`,
            payload,
          );
      setMap(saved);
      setMapForm(saved ? mapToForm(saved) : emptyMapForm);
      toast.info('Map Assessment saved');
    } catch (incomingError) {
      toast.error(incomingError as ApiError | Error);
    } finally {
      setSavingMap(false);
    }
  }

  async function deleteMap() {
    if (!canEditMap || !map || savingMap) {
      return;
    }
    if (
      !window.confirm(
        'Delete this Map Assessment? Linked risks remain but lose their Map link. Map evidences are deleted. This cannot be undone.',
      )
    ) {
      return;
    }

    setSavingMap(true);
    try {
      await apiClient.delete(`/map-assessments/${map.id}`);
      setMap(null);
      setMapForm(emptyMapForm);
      toast.info('Map Assessment deleted');
    } catch (incomingError) {
      toast.error(incomingError as ApiError | Error);
    } finally {
      setSavingMap(false);
    }
  }

  async function submitGenerateRisk(event: FormEvent<HTMLFormElement>) {
    event.preventDefault();
    if (!map || !canGenerateRisk) {
      return;
    }

    setGeneratingRisk(true);
    try {
      await apiClient.post<Risk>(`/map-assessments/${map.id}/generate-risk`, {
        title: generateForm.title.trim(),
        description: generateForm.description.trim(),
        category: generateForm.category,
        cause: generateForm.cause.trim(),
        consequence: generateForm.consequence.trim(),
      });
      setGenerateOpen(false);
      setGenerateForm(emptyGenerateRiskForm);
      const nextRisks = await loadRisks();
      await loadActions(nextRisks);
      setActiveTab('Risks');
      toast.info('Risk created from Map');
    } catch (incomingError) {
      toast.error(incomingError as ApiError | Error);
    } finally {
      setGeneratingRisk(false);
    }
  }

  function openManualRiskDrawer() {
    if (!canGenerateRisk || !projectId) {
      return;
    }

    setManualRiskForm({ ...emptyRiskForm, project_id: projectId });
    setManualRiskOpen(true);
  }

  function closeManualRiskDrawer() {
    if (savingManualRisk) {
      return;
    }

    setManualRiskOpen(false);
    setManualRiskForm({ ...emptyRiskForm, project_id: projectId });
  }

  async function submitManualRisk(event: FormEvent<HTMLFormElement>) {
    event.preventDefault();
    if (!canGenerateRisk || !projectId) {
      return;
    }

    setSavingManualRisk(true);
    try {
      await apiClient.post<Risk>(
        '/risks',
        riskFormToPayload({ ...manualRiskForm, project_id: projectId }),
      );
      toast.info('Risk created');
      setManualRiskOpen(false);
      setManualRiskForm({ ...emptyRiskForm, project_id: projectId });
      const nextRisks = await loadRisks();
      await loadActions(nextRisks);
      setActiveTab('Risks');
    } catch (incomingError) {
      toast.error(incomingError as ApiError | Error);
    } finally {
      setSavingManualRisk(false);
    }
  }

  function openProjectEditor() {
    if (!project || !canEditMap) {
      return;
    }

    setProjectForm(projectToForm(project));
    setProjectEditOpen(true);
  }

  function closeProjectEditor() {
    if (savingProject) {
      return;
    }

    setProjectEditOpen(false);
    setProjectForm(emptyProjectForm);
  }

  async function saveProject(event: FormEvent<HTMLFormElement>) {
    event.preventDefault();
    if (!project || !canEditMap || savingProject) {
      return;
    }

    setSavingProject(true);
    try {
      const saved = await apiClient.put<Project>(
        `/projects/${project.id}`,
        projectFormToPayload(projectForm),
      );
      if (!saved) {
        throw new Error('empty project response');
      }
      setProject(saved);
      setProjectForm(projectToForm(saved));
      setProjectEditOpen(false);
      toast.info('Project saved');
    } catch (incomingError) {
      toast.error(incomingError as ApiError | Error);
    } finally {
      setSavingProject(false);
    }
  }

  async function transitionRetirement(action: 'approve' | 'execute') {
    if (!project || !canRetireProject || retirementSaving) {
      return;
    }
    setRetirementSaving(true);
    try {
      const updated = await apiClient.post<Project>(
        `/projects/${project.id}/retirement/${action}`,
      );
      if (!updated) {
        throw new Error('empty retirement response');
      }
      setProject(updated);
      toast.info(
        action === 'approve'
          ? 'Retirement plan approved'
          : 'Retirement execution recorded',
      );
    } catch (incomingError) {
      toast.error(incomingError as ApiError | Error);
    } finally {
      setRetirementSaving(false);
    }
  }

  async function deleteProject() {
    if (
      !canDeleteProject ||
      !projectId ||
      !project ||
      deletingProject ||
      ['in_production', 'suspended', 'retired'].includes(project.status)
    ) {
      return;
    }

    const confirmed = window.confirm(
      `Delete project "${project.name}"? This deletion is permanent. Map Assessments and their evidences, plus project evidences, will be deleted. Existing risks and their measurements/actions remain, but lose the project and Map links. This cannot be undone.`,
    );
    if (!confirmed) {
      return;
    }

    setDeletingProject(true);
    try {
      await apiClient.delete(`/projects/${projectId}`);
      toast.info('Project deleted');
      navigate('/projects');
    } catch (incomingError) {
      toast.error(incomingError as ApiError | Error);
    } finally {
      setDeletingProject(false);
    }
  }

  if (loading) {
    return (
      <section className="project-detail-page">
        <SkeletonTable rows={6} />
      </section>
    );
  }

  if (error) {
    return <ErrorPanel error={error} onRetry={loadDetail} />;
  }

  if (!project) {
    return (
      <section className="card project-detail-empty">
        <p className="label">Project</p>
        <h1 className="h1">Project not found.</h1>
      </section>
    );
  }

  return (
    <section className="project-detail-page">
      <header className="project-detail-header">
        <div>
          <div className="project-detail-badges">
            <span className="bdg gov">{compactId(project.id)}</span>
            <span className="bdg map">{aiTypeLabels[project.ai_type]}</span>
            <span className={`bdg ${statusBadgeClass[project.status]}`}>
              {projectStatusLabels[project.status]}
            </span>
            {project.criticality ? (
              <span
                className={`bdg ${criticalityBadgeClass[project.criticality]}`}
              >
                {criticalityLabels[project.criticality]} criticality
              </span>
            ) : null}
          </div>
          <h1 className="h1">{project.name}</h1>
          <p className="muted project-detail-subtitle">
            {project.description ||
              'Project-specific context, Map Assessment, risks and actions.'}
          </p>
          {['approved', 'in_production'].includes(project.status) ? (
            <p className="muted project-detail-subtitle" role="note">
              Project status does not verify TEVV or a go/no-go decision. Review
              contextual test evidence, residual risks and the current
              governance policy before deployment.
            </p>
          ) : null}
        </div>
        <div className="project-detail-stats">
          {canEditMap &&
          !(project.status === 'retired' && !project.retirement_executed_at) ? (
            <button
              className="btn acc"
              disabled={savingProject}
              type="button"
              onClick={openProjectEditor}
            >
              Edit project
            </button>
          ) : null}
          {canDeleteProject &&
          !['in_production', 'suspended', 'retired'].includes(
            project.status,
          ) ? (
            <button
              className="btn gh"
              disabled={deletingProject}
              type="button"
              onClick={() => void deleteProject()}
            >
              {deletingProject ? 'Deleting...' : 'Delete project'}
            </button>
          ) : null}
          {canDeleteProject &&
          ['in_production', 'suspended', 'retired'].includes(project.status) ? (
            <span className="muted">
              Active and retired projects cannot be deleted.
            </span>
          ) : null}
          {canReadAudit ? (
            <button
              className="btn gh"
              type="button"
              onClick={() => setAuditOpen(true)}
            >
              History
            </button>
          ) : null}
          <div className="card project-detail-stat">
            <span className="label">Map</span>
            <strong>{map ? mapStatusLabels[map.status] : 'Not started'}</strong>
          </div>
          <div className="card project-detail-stat">
            <span className="label">Risks</span>
            <strong>{risks.length}</strong>
          </div>
          <div className="card project-detail-stat">
            <span className="label">Actions</span>
            <strong>{actions.length}</strong>
          </div>
        </div>
      </header>

      <OperationalReview
        key={project.id}
        id={project.id}
        canWrite={canGenerateRisk}
        canDecide={canRetireProject}
        reload={loadDetail}
      />
      <EntityEvidences
        entityType="project"
        entityId={project.id}
        title="Project evidences"
      />

      <nav
        aria-label="Project detail tabs"
        className="tabs project-detail-tabs"
      >
        {TABS.map((tab) => (
          <button
            className={`t ${activeTab === tab ? 'act' : ''}`}
            key={tab}
            onClick={() => setActiveTab(tab)}
            type="button"
          >
            {tab}
          </button>
        ))}
      </nav>

      {activeTab === 'Overview' ? (
        <>
          <OverviewTab
            canRetire={canRetireProject}
            onApproveRetirement={() => void transitionRetirement('approve')}
            onExecuteRetirement={() => void transitionRetirement('execute')}
            project={project}
            retirementSaving={retirementSaving}
          />
          <SupplierInventory
            projectId={project.id}
            canEdit={canManageSuppliers}
            onChanged={async () => {
              setProject(
                await apiClient.get<Project>(`/projects/${project.id}`),
              );
            }}
          />
        </>
      ) : null}
      {activeTab === 'Map' ? (
        <ProjectMapTab
          canEditMap={canEditMap}
          canGenerateRisk={canGenerateRisk}
          completedMapFields={completedMapFields}
          map={map}
          mapForm={mapForm}
          mapProgress={mapProgress}
          onDeleteMap={() => void deleteMap()}
          savingMap={savingMap}
          setGenerateOpen={setGenerateOpen}
          setMapForm={setMapForm}
          startMapAssessment={() => void startMapAssessment()}
          submitMap={(event) => void saveMap(event)}
        />
      ) : null}
      {activeTab === 'Risks' ? (
        <ProjectRisksTab
          canCreateRisk={canGenerateRisk}
          risks={risks}
          onNewRisk={openManualRiskDrawer}
        />
      ) : null}
      {activeTab === 'Actions' ? (
        <ProjectActionsTab
          actions={actions}
          actionsLoading={actionsLoading}
          risks={risks}
        />
      ) : null}

      {generateOpen && map ? (
        <GenerateRiskDrawer
          form={generateForm}
          generatingRisk={generatingRisk}
          onClose={() => {
            if (!generatingRisk) {
              setGenerateOpen(false);
            }
          }}
          onSubmit={(event) => void submitGenerateRisk(event)}
          setForm={setGenerateForm}
        />
      ) : null}
      {projectEditOpen ? (
        <ProjectEditModal
          canRetire={canRetireProject}
          form={projectForm}
          savingProject={savingProject}
          onClose={closeProjectEditor}
          onSubmit={(event) => void saveProject(event)}
          setForm={setProjectForm}
        />
      ) : null}
      {manualRiskOpen ? (
        <div
          className="drawer-overlay"
          role="presentation"
          onMouseDown={closeManualRiskDrawer}
        >
          <section
            aria-label="Create risk"
            className="project-modal card"
            role="dialog"
            aria-modal="true"
            onMouseDown={(event) => event.stopPropagation()}
          >
            <RiskForm
              fixedProjectName={project.name}
              form={manualRiskForm}
              saving={savingManualRisk}
              onClose={closeManualRiskDrawer}
              onSubmit={(event) => void submitManualRisk(event)}
              setForm={setManualRiskForm}
            />
          </section>
        </div>
      ) : null}
      <AuditTrailDrawer
        entityId={project.id}
        entityType="project"
        open={auditOpen}
        title={`History - ${project.name}`}
        onClose={() => setAuditOpen(false)}
      />
    </section>
  );
}
