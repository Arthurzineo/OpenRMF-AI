/* eslint-disable react-refresh/only-export-components */
import {
  forwardRef,
  useCallback,
  useEffect,
  useMemo,
  useRef,
  useState,
  type HTMLAttributes,
} from 'react';
import {
  DndContext,
  DragOverlay,
  PointerSensor,
  useDraggable,
  useDroppable,
  useSensor,
  useSensors,
  type DragEndEvent,
  type DragStartEvent,
} from '@dnd-kit/core';
import { Link } from 'react-router-dom';

import {
  ManagementActionForm,
  type ManagementActionResponse,
} from '../components/ManagementActionForm';
import { ErrorPanel } from '../components/feedback/ErrorPanel';
import { Skeleton } from '../components/feedback/Skeleton';
import { useToast } from '../components/feedback/ToastContext';
import { ApiError, apiClient } from '../lib/apiClient';
import { formatOwnerName } from '../lib/owners';
import { ActionManagementEdit, useCan } from '../lib/rbac';
import { useOrgMembers } from '../lib/useOrgMembers';

export const managementStatuses = [
  'new',
  'under_review',
  'plan_defined',
  'in_mitigation',
  'waiting_evidence',
  'accepted',
  'mitigated',
  'monitoring',
  'closed',
] as const;

export type ManagementStatus = (typeof managementStatuses)[number];

export interface KanbanItem {
  id: string;
  title: string;
  owner_user_id: string | null;
  priority: Priority | null;
  due_date: string | null;
  risk_id: string | null;
  profile_item_id: string | null;
}

export type KanbanBoard = Record<ManagementStatus, KanbanItem[]>;

type Priority = 'low' | 'medium' | 'high' | 'critical';

interface Filters {
  owner_user_id: string;
  priority: Priority | '';
  risk_id: string;
}

type MoveResult =
  | { status: 'noop'; board: KanbanBoard }
  | { status: 'blocked'; board: KanbanBoard; message: string }
  | { status: 'invalid'; board: KanbanBoard; message: string }
  | { status: 'moved'; board: KanbanBoard }
  | { status: 'rollback'; board: KanbanBoard; error: unknown; message: string };

interface TryMoveParams {
  board: KanbanBoard;
  canEdit: boolean;
  cardId: string;
  onOptimistic?: (board: KanbanBoard) => void;
  persist: (cardId: string, status: ManagementStatus) => Promise<unknown>;
  toStatus: ManagementStatus;
}

const emptyFilters: Filters = {
  owner_user_id: '',
  priority: '',
  risk_id: '',
};

const statusLabels: Record<ManagementStatus, string> = {
  new: 'New',
  under_review: 'Under Review',
  plan_defined: 'Plan Defined',
  in_mitigation: 'In Mitigation',
  waiting_evidence: 'Waiting Evidence',
  accepted: 'Accepted',
  mitigated: 'Mitigated',
  monitoring: 'Monitoring',
  closed: 'Closed',
};

const priorityLabels: Record<Priority, string> = {
  critical: 'Critical',
  high: 'High',
  medium: 'Medium',
  low: 'Low',
};

const priorityBadgeClass: Record<Priority, string> = {
  critical: 'crit',
  high: 'high',
  medium: 'med',
  low: 'low',
};

export const allowedTransitions: Record<
  ManagementStatus,
  readonly ManagementStatus[]
> = {
  new: ['under_review'],
  under_review: ['new', 'plan_defined', 'accepted', 'closed'],
  plan_defined: ['under_review', 'in_mitigation', 'accepted'],
  in_mitigation: ['plan_defined', 'waiting_evidence', 'mitigated'],
  waiting_evidence: ['mitigated', 'in_mitigation'],
  mitigated: ['in_mitigation', 'waiting_evidence', 'monitoring', 'closed'],
  accepted: ['under_review', 'plan_defined', 'monitoring', 'closed'],
  monitoring: ['mitigated', 'accepted', 'closed'],
  closed: ['under_review', 'mitigated', 'accepted', 'monitoring'],
};

function toApiError(error: unknown) {
  if (error instanceof ApiError) {
    return error;
  }

  return new ApiError({
    code: 'MANAGE_KANBAN_UNAVAILABLE',
    message:
      error instanceof Error
        ? error.message
        : 'Could not load the kanban board.',
    status: 0,
  });
}

export function isAllowedStatusTransition(
  from: ManagementStatus,
  to: ManagementStatus,
): boolean {
  return from === to || allowedTransitions[from].includes(to);
}

export function getDropTargetState(
  activeStatus: ManagementStatus | null,
  targetStatus: ManagementStatus,
  canEdit: boolean,
): 'valid' | 'invalid' | null {
  if (!activeStatus || !canEdit) {
    return null;
  }

  return isAllowedStatusTransition(activeStatus, targetStatus)
    ? 'valid'
    : 'invalid';
}

export function consumeSuppressedCardClick(suppressNextClickRef: {
  current: boolean;
}): boolean {
  if (!suppressNextClickRef.current) {
    return false;
  }

  suppressNextClickRef.current = false;
  return true;
}

export function emptyBoard(): KanbanBoard {
  return managementStatuses.reduce((board, status) => {
    board[status] = [];
    return board;
  }, {} as KanbanBoard);
}

export function normalizeKanbanBoard(
  board: Partial<KanbanBoard> | null | undefined,
): KanbanBoard {
  const nextBoard = emptyBoard();

  for (const status of managementStatuses) {
    nextBoard[status] = Array.isArray(board?.[status]) ? board[status] : [];
  }

  return nextBoard;
}

export function moveKanbanCard(
  board: KanbanBoard,
  cardId: string,
  fromStatus: ManagementStatus,
  toStatus: ManagementStatus,
): KanbanBoard {
  if (fromStatus === toStatus) {
    return board;
  }

  const card = board[fromStatus].find((item) => item.id === cardId);

  if (!card) {
    return board;
  }

  return {
    ...board,
    [fromStatus]: board[fromStatus].filter((item) => item.id !== cardId),
    [toStatus]: [...board[toStatus], card],
  };
}

export async function tryMoveKanbanCard({
  board,
  canEdit,
  cardId,
  onOptimistic,
  persist,
  toStatus,
}: TryMoveParams): Promise<MoveResult> {
  const fromStatus = findCardStatus(board, cardId);

  if (!fromStatus || fromStatus === toStatus) {
    return { status: 'noop', board };
  }

  if (!canEdit) {
    return {
      status: 'blocked',
      board,
      message: 'Your role can view the kanban board, but cannot edit status.',
    };
  }

  if (!isAllowedStatusTransition(fromStatus, toStatus)) {
    return {
      status: 'invalid',
      board,
      message: `Transicao invalida: ${statusLabels[fromStatus]} para ${statusLabels[toStatus]}.`,
    };
  }

  const optimisticBoard = moveKanbanCard(board, cardId, fromStatus, toStatus);
  onOptimistic?.(optimisticBoard);

  try {
    await persist(cardId, toStatus);
    return { status: 'moved', board: optimisticBoard };
  } catch (error) {
    return {
      status: 'rollback',
      board,
      error,
      message: rollbackMessage(error),
    };
  }
}

function rollbackMessage(error: unknown) {
  if (error instanceof ApiError && error.status === 403) {
    return 'Fechar esta action exige perfil admin ou ser o owner da action.';
  }

  if (
    error instanceof ApiError &&
    (error.status === 422 || error.code === 'invalid_status_transition')
  ) {
    return 'O backend rejeitou a transicao de status.';
  }

  return 'Could not update the status. The action returned to its original column.';
}

function findCardStatus(
  board: KanbanBoard,
  cardId: string,
): ManagementStatus | null {
  return (
    managementStatuses.find((status) =>
      board[status].some((item) => item.id === cardId),
    ) ?? null
  );
}

function buildKanbanPath(filters: Filters) {
  const query = new URLSearchParams();

  if (filters.owner_user_id.trim()) {
    query.set('owner_user_id', filters.owner_user_id.trim());
  }
  if (filters.priority) {
    query.set('priority', filters.priority);
  }
  if (filters.risk_id.trim()) {
    query.set('risk_id', filters.risk_id.trim());
  }

  const queryString = query.toString();
  return queryString
    ? `/management/kanban?${queryString}`
    : '/management/kanban';
}

function compactId(value: string | null | undefined) {
  if (!value) {
    return 'Unassigned';
  }

  return value.length > 8 ? value.slice(0, 8) : value;
}

function formatDueDate(value: string | null) {
  if (!value) {
    return 'No due date';
  }

  const date = new Date(value);
  if (Number.isNaN(date.getTime())) {
    return value;
  }

  return new Intl.DateTimeFormat('en', { dateStyle: 'medium' }).format(date);
}

export function ManageKanban() {
  const canEdit = useCan(ActionManagementEdit);
  const toast = useToast();
  const { members } = useOrgMembers();
  const sensors = useSensors(
    useSensor(PointerSensor, { activationConstraint: { distance: 6 } }),
  );
  const [board, setBoard] = useState<KanbanBoard>(() => emptyBoard());
  const [filters, setFilters] = useState<Filters>(emptyFilters);
  const [loading, setLoading] = useState(true);
  const [error, setError] = useState<ApiError | null>(null);
  const [activeId, setActiveId] = useState<string | null>(null);
  const [selectedAction, setSelectedAction] =
    useState<ManagementActionResponse | null>(null);
  const suppressNextClickRef = useRef(false);
  const suppressNextClickTimeoutRef = useRef<number | null>(null);

  const loadKanban = useCallback(async () => {
    setLoading(true);
    setError(null);

    try {
      const response = await apiClient.get<Partial<KanbanBoard>>(
        buildKanbanPath(filters),
      );
      setBoard(normalizeKanbanBoard(response));
    } catch (incomingError) {
      setError(toApiError(incomingError));
    } finally {
      setLoading(false);
    }
  }, [filters]);

  useEffect(() => {
    const timeoutId = window.setTimeout(() => {
      void loadKanban();
    }, 0);

    return () => window.clearTimeout(timeoutId);
  }, [loadKanban]);

  useEffect(() => {
    return () => {
      if (suppressNextClickTimeoutRef.current !== null) {
        window.clearTimeout(suppressNextClickTimeoutRef.current);
      }
    };
  }, []);

  const totalCards = useMemo(
    () =>
      managementStatuses.reduce(
        (total, status) => total + board[status].length,
        0,
      ),
    [board],
  );
  const activeCard = useMemo(() => {
    if (!activeId) {
      return null;
    }

    const status = findCardStatus(board, activeId);
    return status
      ? (board[status].find((item) => item.id === activeId) ?? null)
      : null;
  }, [activeId, board]);
  const activeStatus = useMemo(
    () => (activeId ? findCardStatus(board, activeId) : null),
    [activeId, board],
  );
  const ownerNamesById = useMemo(
    () => new Map(members.map((member) => [member.user_id, member.name])),
    [members],
  );

  const persistStatus = useCallback(
    (cardId: string, status: ManagementStatus) => {
      return apiClient.put(`/management/actions/${cardId}`, { status });
    },
    [],
  );

  const handleDragStart = useCallback((event: DragStartEvent) => {
    setActiveId(String(event.active.id));
  }, []);

  const suppressNextCardClick = useCallback(() => {
    suppressNextClickRef.current = true;
    if (suppressNextClickTimeoutRef.current !== null) {
      window.clearTimeout(suppressNextClickTimeoutRef.current);
    }
    suppressNextClickTimeoutRef.current = window.setTimeout(() => {
      suppressNextClickRef.current = false;
      suppressNextClickTimeoutRef.current = null;
    }, 250);
  }, []);

  const consumeNextCardClickSuppression = useCallback(() => {
    const shouldSuppress = consumeSuppressedCardClick(suppressNextClickRef);
    if (shouldSuppress && suppressNextClickTimeoutRef.current !== null) {
      window.clearTimeout(suppressNextClickTimeoutRef.current);
      suppressNextClickTimeoutRef.current = null;
    }
    return shouldSuppress;
  }, []);

  const handleDragCancel = useCallback(() => {
    setActiveId(null);
    suppressNextCardClick();
  }, [suppressNextCardClick]);

  const handleDragEnd = useCallback(
    async (event: DragEndEvent) => {
      setActiveId(null);
      suppressNextCardClick();
      const cardId = String(event.active.id);
      const toStatus = event.over?.id;

      if (!isManagementStatus(toStatus)) {
        return;
      }

      const result = await tryMoveKanbanCard({
        board,
        canEdit,
        cardId,
        onOptimistic: setBoard,
        persist: persistStatus,
        toStatus,
      });

      if (result.status === 'invalid' || result.status === 'blocked') {
        toast.error(result.message);
      }
      if (result.status === 'rollback') {
        setBoard(result.board);
        toast.error(result.message);
      }
    },
    [board, canEdit, persistStatus, suppressNextCardClick, toast],
  );

  const openAction = useCallback(
    async (cardId: string) => {
      if (!canEdit) {
        return;
      }

      try {
        const action = await apiClient.get<ManagementActionResponse>(
          `/management/actions/${cardId}`,
        );
        if (action) {
          setSelectedAction(action);
        }
      } catch (incomingError) {
        if (incomingError instanceof ApiError && incomingError.status === 404) {
          toast.error(
            'This management action was not found. Refreshing the board.',
          );
          await loadKanban();
          return;
        }

        toast.error(incomingError as ApiError | Error);
      }
    },
    [canEdit, loadKanban, toast],
  );

  function updateFilter(name: keyof Filters, value: string) {
    setFilters((current) => ({ ...current, [name]: value }));
  }

  if (loading) {
    return (
      <section className="manage-kanban-page">
        <section className="card manage-kanban-loading">
          <Skeleton variant="text" className="manage-kanban-skeleton-title" />
          <Skeleton className="manage-kanban-skeleton-board" />
        </section>
      </section>
    );
  }

  if (error) {
    return <ErrorPanel error={error} onRetry={loadKanban} />;
  }

  return (
    <section className="manage-kanban-page">
      <header className="manage-kanban-header">
        <div>
          <p className="label">Manage</p>
          <h1 className="h1">Management Kanban</h1>
          <p className="muted manage-kanban-subtitle">
            Closing an action does not close its risk. Review the risk
            separately.
          </p>
        </div>
        <div className="manage-kanban-summary">
          <span className="bdg man">{totalCards} Actions</span>
          <span className="mono dim">
            {canEdit ? 'Drag enabled' : 'Read only'}
          </span>
        </div>
      </header>

      {!canEdit ? (
        <section
          className="card manage-kanban-readonly"
          aria-label="Read only mode"
        >
          Your current role can view management actions but cannot move them
          between statuses.
        </section>
      ) : null}

      <section
        className="card manage-kanban-filters"
        aria-label="Kanban filters"
      >
        <label
          className="manage-kanban-filter-label"
          htmlFor="manage-owner-filter"
        >
          Owner
          <input
            id="manage-owner-filter"
            className="inp"
            value={filters.owner_user_id}
            onChange={(event) =>
              updateFilter('owner_user_id', event.target.value)
            }
            placeholder="owner_user_id"
            type="text"
          />
        </label>
        <label
          className="manage-kanban-filter-label"
          htmlFor="manage-priority-filter"
        >
          Priority
          <select
            id="manage-priority-filter"
            className="inp"
            value={filters.priority}
            onChange={(event) => updateFilter('priority', event.target.value)}
          >
            <option value="">All priorities</option>
            {Object.entries(priorityLabels).map(([value, label]) => (
              <option key={value} value={value}>
                {label}
              </option>
            ))}
          </select>
        </label>
        <label
          className="manage-kanban-filter-label"
          htmlFor="manage-risk-filter"
        >
          Risk
          <input
            id="manage-risk-filter"
            className="inp"
            value={filters.risk_id}
            onChange={(event) => updateFilter('risk_id', event.target.value)}
            placeholder="risk_id"
            type="text"
          />
        </label>
      </section>

      {totalCards === 0 ? (
        <section
          className="card manage-kanban-empty-board"
          aria-label="Empty management kanban"
        >
          <div>
            <p className="label">No treatment actions</p>
            <h2 className="h2">
              Create a management action from a risk to populate this board.
            </h2>
          </div>
          <Link className="btn gh" to="/risks">
            Open Risk Register
          </Link>
        </section>
      ) : null}

      <DndContext
        sensors={sensors}
        onDragCancel={handleDragCancel}
        onDragEnd={handleDragEnd}
        onDragStart={handleDragStart}
      >
        <section
          tabIndex={0}
          className="kb manage-kanban-board"
          aria-label="Management action kanban"
        >
          {managementStatuses.map((status) => (
            <KanbanColumn
              canEdit={canEdit}
              dragTargetState={getDropTargetState(
                activeStatus,
                status,
                canEdit,
              )}
              items={board[status]}
              key={status}
              onOpenAction={openAction}
              ownerNamesById={ownerNamesById}
              shouldSuppressOpen={consumeNextCardClickSuppression}
              status={status}
              title={statusLabels[status]}
            />
          ))}
        </section>
        <DragOverlay>
          {activeCard ? (
            <KanbanCardBody
              item={activeCard}
              className="manage-kanban-card-overlay"
              ownerLabel={formatOwnerName(
                activeCard.owner_user_id,
                ownerNamesById,
              )}
            />
          ) : null}
        </DragOverlay>
      </DndContext>
      {selectedAction ? (
        <ManagementActionForm
          mode="edit"
          action={selectedAction}
          onClose={() => setSelectedAction(null)}
          onDeleted={async () => {
            setSelectedAction(null);
            await loadKanban();
          }}
          onUpdated={async () => {
            setSelectedAction(null);
            await loadKanban();
          }}
        />
      ) : null}
    </section>
  );
}

function KanbanColumn({
  canEdit,
  dragTargetState,
  items,
  onOpenAction,
  ownerNamesById,
  shouldSuppressOpen,
  status,
  title,
}: {
  canEdit: boolean;
  dragTargetState: 'valid' | 'invalid' | null;
  items: KanbanItem[];
  onOpenAction: (cardId: string) => void;
  ownerNamesById: Map<string, string>;
  shouldSuppressOpen: () => boolean;
  status: ManagementStatus;
  title: string;
}) {
  const { isOver, setNodeRef } = useDroppable({ id: status });
  const className = [
    'col',
    isOver ? 'manage-kanban-col-over' : '',
    dragTargetState === 'valid' ? 'manage-kanban-col-valid' : '',
    dragTargetState === 'invalid' ? 'manage-kanban-col-invalid' : '',
  ]
    .filter(Boolean)
    .join(' ');

  return (
    <article className={className} ref={setNodeRef}>
      <div className="col-h">
        <span>{title}</span>
        <span className="ct">{items.length}</span>
      </div>
      {items.length === 0 ? (
        <div className="manage-kanban-empty">No actions</div>
      ) : null}
      {items.map((item) => (
        <KanbanCard
          canEdit={canEdit}
          item={item}
          key={item.id}
          onOpen={() => onOpenAction(item.id)}
          ownerLabel={formatOwnerName(item.owner_user_id, ownerNamesById)}
          shouldSuppressOpen={shouldSuppressOpen}
        />
      ))}
    </article>
  );
}

function KanbanCard({
  canEdit,
  item,
  onOpen,
  ownerLabel,
  shouldSuppressOpen,
}: {
  canEdit: boolean;
  item: KanbanItem;
  onOpen: () => void;
  ownerLabel: string;
  shouldSuppressOpen: () => boolean;
}) {
  const { attributes, listeners, setNodeRef, transform, isDragging } =
    useDraggable({
      id: item.id,
      disabled: !canEdit,
    });
  const style = {
    transform: transform
      ? `translate3d(${transform.x}px, ${transform.y}px, 0)`
      : undefined,
    transition: isDragging ? 'none' : undefined,
  };

  return (
    <KanbanCardBody
      {...listeners}
      {...attributes}
      className={isDragging ? 'manage-kanban-card-dragging' : undefined}
      item={item}
      ownerLabel={ownerLabel}
      ref={setNodeRef}
      style={style}
      onClick={() => {
        if (!canEdit || isDragging) {
          return;
        }
        if (shouldSuppressOpen()) {
          return;
        }
        onOpen();
      }}
      onKeyDown={(event) => {
        if (!canEdit || isDragging) {
          return;
        }
        if (event.key === 'Enter' || event.key === ' ') {
          event.preventDefault();
          onOpen();
        }
      }}
      role={canEdit ? 'button' : undefined}
      tabIndex={canEdit ? 0 : undefined}
    />
  );
}

const KanbanCardBody = forwardRef<
  HTMLElement,
  {
    className?: string;
    item: KanbanItem;
    ownerLabel: string;
  } & HTMLAttributes<HTMLElement>
>(function KanbanCardBodyInner({ className, item, ownerLabel, ...props }, ref) {
  const priority = item.priority;

  return (
    <article
      className={`kc manage-kanban-card ${className ?? ''}`}
      ref={ref}
      {...props}
    >
      <div className="tt">{item.title}</div>
      <div className="meta">
        {priority ? (
          <span className={`bdg ${priorityBadgeClass[priority]}`}>
            {priorityLabels[priority]}
          </span>
        ) : (
          <span className="bdg">No priority</span>
        )}
        <span className="manage-kanban-card-spacer" />
        <span className="mono">{ownerLabel}</span>
      </div>
      <div className="manage-kanban-card-foot mono">
        <span>{formatDueDate(item.due_date)}</span>
        <span>
          {item.risk_id
            ? `risk ${compactId(item.risk_id)}`
            : `profile ${compactId(item.profile_item_id)}`}
        </span>
      </div>
    </article>
  );
});

function isManagementStatus(value: unknown): value is ManagementStatus {
  return (
    typeof value === 'string' &&
    managementStatuses.some((status) => status === value)
  );
}
