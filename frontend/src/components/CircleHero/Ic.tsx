import type { ReactNode } from 'react';

export type CircleFunction = 'govern' | 'map' | 'measure' | 'manage';

export const Ic: Record<CircleFunction, ReactNode> = {
  govern: (
    <g
      fill="none"
      stroke="currentColor"
      strokeWidth="1.4"
      strokeLinecap="round"
      strokeLinejoin="round"
    >
      <path d="M12 3 4 6v6c0 4 3.5 7 8 8 4.5-1 8-4 8-8V6l-8-3z" />
    </g>
  ),
  map: (
    <g
      fill="none"
      stroke="currentColor"
      strokeWidth="1.4"
      strokeLinecap="round"
      strokeLinejoin="round"
    >
      <path d="M3 7v12l5-2 8 2 5-2V5l-5 2-8-2L3 7z" />
      <path d="M8 5v12M16 7v12" />
    </g>
  ),
  measure: (
    <g
      fill="none"
      stroke="currentColor"
      strokeWidth="1.4"
      strokeLinecap="round"
      strokeLinejoin="round"
    >
      <path d="M3 20V8M9 20V4M15 20v-9M21 20v-5" />
    </g>
  ),
  manage: (
    <g
      fill="none"
      stroke="currentColor"
      strokeWidth="1.4"
      strokeLinecap="round"
      strokeLinejoin="round"
    >
      <rect x="3" y="4" width="7" height="7" rx="1" />
      <rect x="14" y="4" width="7" height="7" rx="1" />
      <rect x="3" y="13" width="7" height="7" rx="1" />
      <rect x="14" y="13" width="7" height="7" rx="1" />
    </g>
  ),
};
