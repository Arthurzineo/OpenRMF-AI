import { useState } from 'react';

import styles from './CircleHero.module.css';
import { Ic, type CircleFunction } from './Ic';

interface CircleHeroProps {
  size?: number;
  onSelectFunction?: (f: CircleFunction) => void;
  activeFunction?: CircleFunction;
}

const COLORS: Record<CircleFunction, { fill: string; text: string }> = {
  govern: { fill: 'var(--accent)', text: '#fff' },
  map: { fill: 'var(--green)', text: '#fff' },
  measure: { fill: 'var(--gold)', text: '#fff' },
  manage: { fill: 'var(--navy)', text: '#fff' },
};

const TIP_TEXT: Record<CircleFunction, string> = {
  govern: 'Global organizational layer',
  map: 'Project-specific context & risks',
  measure: 'Quantify impact x probability',
  manage: 'Treat, monitor, close',
};

interface Segment {
  key: Exclude<CircleFunction, 'govern'>;
  start: number;
  end: number;
  label: string;
  fill: string;
  text: string;
}

export function CircleHero({
  size = 320,
  onSelectFunction,
  activeFunction,
}: CircleHeroProps) {
  const [hovered, setHovered] = useState<CircleFunction | null>(null);
  const r = size / 2;
  const cx = r;
  const cy = r;
  // outer ring quadrant arcs (3 segments + Govern center)
  const ring = 12;
  const rOut = r - 4;
  const rIn = r * 0.55;
  const arcPath = (startDeg: number, endDeg: number) => {
    const sx = cx + rOut * Math.cos(((startDeg - 90) * Math.PI) / 180);
    const sy = cy + rOut * Math.sin(((startDeg - 90) * Math.PI) / 180);
    const ex = cx + rOut * Math.cos(((endDeg - 90) * Math.PI) / 180);
    const ey = cy + rOut * Math.sin(((endDeg - 90) * Math.PI) / 180);
    const sxi = cx + rIn * Math.cos(((endDeg - 90) * Math.PI) / 180);
    const syi = cy + rIn * Math.sin(((endDeg - 90) * Math.PI) / 180);
    const exi = cx + rIn * Math.cos(((startDeg - 90) * Math.PI) / 180);
    const eyi = cy + rIn * Math.sin(((startDeg - 90) * Math.PI) / 180);
    const large = endDeg - startDeg > 180 ? 1 : 0;
    return `M ${sx} ${sy} A ${rOut} ${rOut} 0 ${large} 1 ${ex} ${ey} L ${sxi} ${syi} A ${rIn} ${rIn} 0 ${large} 0 ${exi} ${eyi} Z`;
  };
  // 3 equal arcs starting at top
  const segs: Segment[] = [
    { key: 'map', start: 240, end: 360, label: 'Map', ...COLORS.map },
    { key: 'measure', start: 0, end: 120, label: 'Measure', ...COLORS.measure },
    { key: 'manage', start: 120, end: 240, label: 'Manage', ...COLORS.manage },
  ];
  const labelPos = (mid: number) => ({
    x: cx + ((rOut + rIn) / 2) * Math.cos(((mid - 90) * Math.PI) / 180),
    y: cy + ((rOut + rIn) / 2) * Math.sin(((mid - 90) * Math.PI) / 180),
  });
  const visualActive = hovered ?? activeFunction ?? null;
  const selectFunction = (f: CircleFunction) => {
    onSelectFunction?.(f);
  };

  void ring;

  return (
    <div className={styles.root}>
      <svg
        width={size}
        height={size}
        viewBox={`0 0 ${size} ${size}`}
        className={styles.svg}
      >
        <defs>
          <filter id="v1soft" x="-20%" y="-20%" width="140%" height="140%">
            <feGaussianBlur stdDeviation="1.2" />
          </filter>
        </defs>
        {/* outer ring background */}
        <circle
          cx={cx}
          cy={cy}
          r={rOut + 1}
          fill="var(--soft)"
          stroke="var(--line)"
        />
        <g
          style={{
            transformOrigin: `${cx}px ${cy}px`,
            transition: 'transform .8s cubic-bezier(.2,.7,.3,1)',
            transform: visualActive ? 'rotate(6deg)' : 'rotate(0)',
          }}
        >
          {segs.map((s) => {
            const mid = (s.start + s.end) / 2;
            const p = labelPos(mid);
            const active = visualActive === s.key;
            return (
              <g
                key={s.key}
                className={styles.segment}
                role="button"
                tabIndex={0}
                aria-label={s.label}
                onClick={() => selectFunction(s.key)}
                onKeyDown={(event) => {
                  if (event.key === 'Enter' || event.key === ' ') {
                    event.preventDefault();
                    selectFunction(s.key);
                  }
                }}
                onMouseEnter={() => setHovered(s.key)}
                onMouseLeave={() => setHovered(null)}
                onFocus={() => setHovered(s.key)}
                onBlur={() => setHovered(null)}
                style={{
                  transition: 'opacity .2s',
                  opacity: visualActive && !active ? 0.55 : 1,
                }}
              >
                <path
                  d={arcPath(s.start, s.end)}
                  fill={s.fill}
                  opacity={active ? 1 : 0.92}
                  stroke="var(--panel)"
                  strokeWidth="2"
                />
                <g
                  transform={`translate(${p.x - 10} ${p.y - 22})`}
                  color={s.text}
                >
                  <svg width="20" height="20" viewBox="0 0 24 24">
                    {Ic[s.key]}
                  </svg>
                </g>
                <text
                  x={p.x}
                  y={p.y + 12}
                  fill={s.text}
                  fontSize="13"
                  fontWeight="600"
                  textAnchor="middle"
                  style={{ letterSpacing: '-.01em' }}
                >
                  {s.label}
                </text>
              </g>
            );
          })}
        </g>
        {/* Govern center */}
        <circle
          className={styles.govern}
          cx={cx}
          cy={cy}
          r={rIn - 4}
          fill={COLORS.govern.fill}
          role="button"
          tabIndex={0}
          aria-label="Govern"
          onClick={() => selectFunction('govern')}
          onKeyDown={(event) => {
            if (event.key === 'Enter' || event.key === ' ') {
              event.preventDefault();
              selectFunction('govern');
            }
          }}
          onMouseEnter={() => setHovered('govern')}
          onMouseLeave={() => setHovered(null)}
          onFocus={() => setHovered('govern')}
          onBlur={() => setHovered(null)}
          style={{
            cursor: 'pointer',
            filter: visualActive === 'govern' ? 'brightness(1.1)' : 'none',
            transition: 'filter .2s',
          }}
        />
        <g
          transform={`translate(${cx - 10} ${cy - 30})`}
          color="#fff"
          pointerEvents="none"
        >
          <svg width="20" height="20" viewBox="0 0 24 24">
            {Ic.govern}
          </svg>
        </g>
        <text
          x={cx}
          y={cy - 2}
          fill="#fff"
          fontSize="14"
          fontWeight="700"
          textAnchor="middle"
          pointerEvents="none"
        >
          Govern
        </text>
        <text
          x={cx}
          y={cy + 14}
          fill="rgba(255,255,255,.7)"
          fontSize="9"
          textAnchor="middle"
          pointerEvents="none"
          style={{ letterSpacing: '.08em', textTransform: 'uppercase' }}
        >
          AI Risk Mgmt
        </text>
      </svg>
      {visualActive ? (
        <div className={styles.tip}>{TIP_TEXT[visualActive]}</div>
      ) : null}
    </div>
  );
}

export type { CircleFunction, CircleHeroProps };
