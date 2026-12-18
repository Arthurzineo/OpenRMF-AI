import { OrgProfileLevelPage } from './orgProfile/orgProfileData';

export function OrgProfileCurrent() {
  return (
    <OrgProfileLevelPage
      endpoint="/profile/current"
      field="current_level"
      heading="Current maturity checklist"
      subtitle="Define where the organization is today across the AI RMF functions."
      tabTitle="Current Profile"
    />
  );
}
