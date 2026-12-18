import clsx from 'clsx';

import {
  isEditableLevel,
  levelButtonLabel,
  levelValues,
  type LevelField,
  type ProfileItem,
} from '../orgProfileModel';

interface LevelDotsProps {
  item: ProfileItem;
  field: LevelField;
  canEdit: boolean;
  saving: boolean;
  onChange: (item: ProfileItem, value: number) => void;
}

export function LevelDots({
  item,
  field,
  canEdit,
  saving,
  onChange,
}: LevelDotsProps) {
  const level = item[field];

  return (
    <span
      className="lvl org-profile-levels"
      role="group"
      aria-label={`${field} for ${item.title}`}
    >
      {levelValues.map((value) => {
        const active = isEditableLevel(level) && value <= level;

        return (
          <button
            aria-label={levelButtonLabel(item, field, value)}
            className={clsx('org-profile-level-dot', active && 'on')}
            disabled={!canEdit || saving}
            key={value}
            onClick={() => onChange(item, value)}
            title={`${value}`}
            type="button"
          />
        );
      })}
      {!isEditableLevel(level) ? (
        <span className="mono dim org-profile-na">N/A</span>
      ) : null}
    </span>
  );
}
