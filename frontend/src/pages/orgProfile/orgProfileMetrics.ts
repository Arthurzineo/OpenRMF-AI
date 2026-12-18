import type { ProfileItem } from './orgProfileData';

type ProfileFunction = ProfileItem['function'];
type GroupedProfileItems = Record<ProfileFunction, ProfileItem[]>;

export function targetProgressForItems(items: ProfileItem[]): number | null {
  const ratios = items
    .map((item) => {
      const target = item.target_level ?? 0;
      const current = item.current_level ?? 0;
      return target > 0 ? Math.min(current / target, 1) : null;
    })
    .filter((value): value is number => value !== null);

  if (ratios.length === 0) {
    return null;
  }

  return (
    Math.round(
      (ratios.reduce((sum, value) => sum + value, 0) / ratios.length) *
        100 *
        10,
    ) / 10
  );
}

export function targetProgressByFunction(
  groups: GroupedProfileItems,
): Record<ProfileFunction, number | null> {
  const progress = {} as Record<ProfileFunction, number | null>;
  for (const key of Object.keys(groups) as ProfileFunction[]) {
    progress[key] = targetProgressForItems(groups[key]);
  }
  return progress;
}

export function overallTargetProgress(
  groups: GroupedProfileItems,
): number | null {
  return targetProgressForItems(Object.values(groups).flat());
}
