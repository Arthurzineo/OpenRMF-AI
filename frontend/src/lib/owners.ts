export function formatOwnerName(
  value: string | null | undefined,
  namesById: Map<string, string>,
) {
  if (!value) {
    return 'Unassigned';
  }

  return namesById.get(value) ?? 'Former member';
}
