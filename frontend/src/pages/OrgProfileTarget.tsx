import { OrgProfileLevelPage } from './orgProfile/orgProfileData';

export function OrgProfileTarget() {
  return (
    <OrgProfileLevelPage
      endpoint="/profile/target"
      field="target_level"
      heading="Target maturity checklist"
      subtitle="Set the maturity profile the organization wants to achieve."
      tabTitle="Target Profile"
    />
  );
}
