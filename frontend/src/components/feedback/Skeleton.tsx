import clsx from 'clsx';

interface SkeletonProps {
  className?: string;
  label?: string;
  variant?: 'text' | 'block';
}

interface SkeletonTableProps {
  rows?: number;
}

export function Skeleton({
  className,
  label,
  variant = 'block',
}: SkeletonProps) {
  return (
    <div
      aria-hidden="true"
      className={clsx(
        'ph skeleton',
        variant === 'text' && 'skeleton-text',
        className,
      )}
    >
      {label}
    </div>
  );
}

export function SkeletonTable({ rows = 4 }: SkeletonTableProps) {
  return (
    <div className="skeleton-table" aria-hidden="true">
      <Skeleton className="skeleton-table-head" />
      {Array.from({ length: rows }, (_, index) => (
        <div className="skeleton-table-row" key={index}>
          <Skeleton variant="text" />
          <Skeleton variant="text" />
          <Skeleton variant="text" />
        </div>
      ))}
    </div>
  );
}
