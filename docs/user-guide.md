# From an AI project to a reviewable decision

[Português](guia.md) · [Permissions](rbac.md) · [Operations](operations.md)

Example: a support assistant might disclose private information in a reply. Use invented examples, not actual customer messages.

## 1. Establish the workspace

Register to create an organization and its first administrator. Select the organization in the top bar before entering data. An admin adds members in **Members** by email, choosing a role. Existing accounts receive membership; for a new account the admin supplies the required account fields. This does not send an invitation link. Confirm membership before assigning responsibility. Do not share an administrator login.

Use the account button to log out locally or everywhere. Email verification appears only when a mail relay is configured. It does not gate registration. If an account has no memberships, ask an organization admin to add it.

## 2. Set expectations

In **Current Profile**, record the actual maturity of each applicable item. In **Target Profile**, set the intended level. Use **Gap Analysis** to find priority gaps, then **Roadmap** to assign an improvement. A roadmap action addresses a profile item; a risk action addresses a risk. Do not create duplicate actions to represent one decision.

In **Governance**, add a risk appetite policy. For this exercise set an active severity limit of 8. A blank limit leaves policy text only. The strictest positive active limit applies. Scores are internal indicators, not NIST grades.

## 3. Map and measure

Create a project for the assistant. Record its purpose, responsible person, environment and criticality. Open its Map, document affected people, data, misuse and limitations. Save and explicitly generate a risk for disclosure. Alternatively create a manual entry in **Risk Register**. Verify the project association before continuing.

Open risk details and record a measurement. Impact 3 × probability 3 gives severity 9, above the example limit. The displayed bands are low 1–4, medium 5–9, high 10–16 and critical 17–25. Record control effectiveness separately; a high score does not automatically change the decision. Explain uncertainty rather than inventing precision.

![Risk register with synthetic examples](screenshots/risks.png)

## 4. Treat and verify

From risk details create a linked action, for example “Review redaction before replies”. Choose an owner, priority, due date and expected evidence. A typical path in **Manage** is New → Under review → Plan defined → In mitigation → Waiting evidence → Mitigated → Monitoring → Closed. Acceptance is an alternative path. Not every jump is valid. To close, a user with action-edit permission must be the owner or an admin. An owner without edit permission cannot close it.

Attach a file or URL to the correct record. An admin or AI governance manager approves or rejects pending submissions. Return a rejected item to pending for reassessment. Approved items can expire; replace expired evidence rather than modifying its prior review. Use the dashboard for approved evidence expiring within 30 days and governance reviews due or overdue. These are in-app reminders, not mail notifications.

Verify the outcome and reassess residual risk. **Closing the action does not establish that the risk is closed.** Review the risk separately and document the decision.

## 5. Communicate and repeat

Before generating a treatment plan, update the **risk status** to treatment planned, in treatment, accepted, mitigated, monitoring or closed as appropriate. New, under-review and measured risks are not included, even if they have actions.

Generate a report: organizational maturity, current vs target, gaps, AI project, risk register, treatment plan or pending evidence. For an AI project choose its name from the project selector. Select a saved row for preview, download JSON or Markdown, or choose **Print / Save PDF** and the browser’s PDF destination. Review print headers before sharing. Generate another snapshot after changes.

Authorized readers can review **Organization activity**. Do not assume that every operation is audited. Keep external records where your retention policy requires them. Revisit the Map after material changes and check evidence dates before the next review.

## Enterprise workflow

[Operational controls, activation, TEVV, incident response, review deadlines and OIDC](operational-controls.md). Check activation rules before upgrading an existing database.
