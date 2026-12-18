import { version } from '../../package.json';

type TocGroup = {
  group: string;
  items: Array<{
    id: string;
    label: string;
  }>;
};

type ContentBlock =
  | { type: 'p'; text: string }
  | { type: 'h2'; text: string }
  | { type: 'ul'; items: string[] }
  | { type: 'callout'; text: string }
  | {
      type: 'steps';
      items: Array<{ number: string; title: string; description: string }>;
    }
  | { type: 'table'; rows: string[][] }
  | {
      type: 'fnGrid';
      items: Array<{ title: string; tone: string; description: string }>;
    };

type DocSection = {
  id: string;
  title: string;
  kicker: string;
  body: ContentBlock[];
};

const toc: TocGroup[] = [
  {
    group: 'Getting started',
    items: [
      { id: 'getting-started', label: 'Welcome' },
      { id: 'quickstart', label: 'Quickstart - 5 steps' },
      { id: 'workspace', label: 'Workspace setup' },
    ],
  },
  {
    group: 'NIST AI RMF',
    items: [
      { id: 'nist-overview', label: 'Framework overview' },
      { id: 'nist-govern', label: 'Govern function' },
      { id: 'nist-map', label: 'Map function' },
      { id: 'nist-measure', label: 'Measure function' },
      { id: 'nist-manage', label: 'Manage function' },
      { id: 'nist-profiles', label: 'Profiles & maturity' },
    ],
  },
  {
    group: 'Using OpenRMF AI',
    items: [
      { id: 'use-profile', label: 'Defining your profile' },
      { id: 'use-projects', label: 'Registering AI projects' },
      { id: 'use-risks', label: 'Identifying & measuring risks' },
      { id: 'use-evidence', label: 'Attaching evidence' },
      { id: 'use-reports', label: 'Generating reports' },
    ],
  },
  {
    group: 'Reference',
    items: [
      { id: 'api', label: 'REST API' },
      { id: 'roles', label: 'Roles & permissions' },
      { id: 'faq', label: 'FAQ' },
    ],
  },
];

const sections: DocSection[] = [
  {
    id: 'getting-started',
    title: 'Welcome to OpenRMF AI',
    kicker: 'Helps operationalize the NIST AI Risk Management Framework',
    body: [
      {
        type: 'p',
        text: 'OpenRMF AI is an open-source platform that helps organizations adopt and operationalize the NIST AI Risk Management Framework (AI RMF 1.0). It turns the framework functions - Govern, Map, Measure, and Manage - into concrete workflows your team can run every day.',
      },
      { type: 'h2', text: 'What you can do here' },
      {
        type: 'ul',
        items: [
          'Define your organizational profile from Current to Target and track maturity',
          'Register AI projects and run a Map workflow per system',
          'Identify, measure Impact x Probability, and treat risks',
          'Attach evidence to support maturity claims and treatment outcomes',
          'Download Markdown or JSON, or print a report to PDF',
        ],
      },
      {
        type: 'callout',
        text: 'Govern is global. Map is project-specific. Measure and Manage consolidate risk across the portfolio.',
      },
    ],
  },
  {
    id: 'quickstart',
    title: 'Quickstart - 5 steps',
    kicker:
      'From empty workspace to your first risk treatment in about 30 minutes',
    body: [
      {
        type: 'steps',
        items: [
          {
            number: '1',
            title: 'Define organizational profile',
            description:
              'Open Org Profile, then Current Profile. Score each subcategory 0-5 across Govern, Map, Measure, and Manage.',
          },
          {
            number: '2',
            title: 'Set Target Profile',
            description:
              'Switch to the Target tab and set the maturity level your organization wants to reach in 12-18 months.',
          },
          {
            number: '3',
            title: 'Register AI projects',
            description:
              'In AI Projects, create a new project and capture type, owner, environment, and criticality.',
          },
          {
            number: '4',
            title: 'Run Map per project',
            description:
              'Open the project Map tab. Fill purpose, data, stakeholders, misuse scenarios, and generate a risk for the Risk Register.',
          },
          {
            number: '5',
            title: 'Measure, Manage, Evidence',
            description:
              'Score Impact x Probability, choose a treatment in Manage, and attach evidence. Generate a report when done.',
          },
        ],
      },
    ],
  },
  {
    id: 'workspace',
    title: 'Workspace setup',
    kicker: 'Membership and organization boundaries',
    body: [
      {
        type: 'p',
        text: 'A workspace represents a single organization. You can have multiple workspaces, such as a parent organization and subsidiary, and switch between them from the topbar.',
      },
      { type: 'h2', text: 'Workspace roles' },
      {
        type: 'table',
        rows: [
          ['Role', 'Typical user', 'Permissions'],
          [
            'Admin',
            'Workspace administrator',
            'Manage membership, settings for governance, projects, risks, evidence and reports.',
          ],
          [
            'AI governance manager',
            'Policy lead',
            'Edit profiles and policies, review evidence, manage risks and read activity.',
          ],
          [
            'Risk analyst',
            'Risk team',
            'Create risks, record measurements, manage actions and generate reports.',
          ],
          [
            'Project owner',
            'System lead',
            'Edit assigned projects and upload evidence.',
          ],
          [
            'Auditor',
            'Independent reviewer',
            'Read records, reports and activity. Cannot approve evidence.',
          ],
        ],
      },
    ],
  },
  {
    id: 'nist-overview',
    title: 'NIST AI RMF - Framework overview',
    kicker: 'AI Risk Management Framework 1.0, published Jan 2023',
    body: [
      {
        type: 'p',
        text: 'The NIST AI Risk Management Framework is a voluntary framework intended to improve the ability of organizations to incorporate trustworthiness considerations into the design, development, use, and evaluation of AI products, services, and systems.',
      },
      {
        type: 'p',
        text: 'The framework is organized around four core functions that operate together as a continuous lifecycle:',
      },
      {
        type: 'fnGrid',
        items: [
          {
            title: 'Govern',
            tone: 'gov',
            description:
              'A culture of risk management is cultivated and present. Organizational policies, processes, and accountability structures are established.',
          },
          {
            title: 'Map',
            tone: 'map',
            description:
              'Context is recognized and risks related to context are identified. The AI system is categorized; capabilities, users, and impacts are characterized.',
          },
          {
            title: 'Measure',
            tone: 'measure',
            description:
              'Identified risks are assessed, analyzed, and tracked. Quantitative, qualitative, or mixed methods are used to evaluate risks.',
          },
          {
            title: 'Manage',
            tone: 'manage',
            description:
              'Risks are prioritized and acted upon based on projected impact. Treatment decisions are made and continuously monitored.',
          },
        ],
      },
      {
        type: 'callout',
        text: 'The framework is risk-based, not prescriptive. It does not tell you what AI to build; it supports how to manage the risk of what you do build.',
      },
    ],
  },
  {
    id: 'nist-govern',
    title: 'Govern - Cultivating a culture of risk management',
    kicker:
      'The cross-cutting function. Applies to the whole organization, not a single AI system.',
    body: [
      {
        type: 'p',
        text: 'Govern is the only function that is global to the organization. It establishes the policies, accountability structures, roles, training, and risk appetite that the other three functions rely on.',
      },
      { type: 'h2', text: 'Set a risk limit' },
      {
        type: 'p',
        text: 'Create a Risk Appetite item in Governance. Set a maximum severity from 1 to 25 and activate the policy. The dashboard uses the lowest active limit across your organization. It flags open risks above that limit without changing their status.',
      },
      {
        type: 'callout',
        text: 'Leave the limit blank for a text-only policy. Review the policy when planning each project; the application does not approve a deployment.',
      },
    ],
  },
  {
    id: 'nist-map',
    title: 'Map - Establishing context for each AI system',
    kicker: 'Project-specific. You run a Map workflow per AI system.',
    body: [
      {
        type: 'p',
        text: 'Map is where you describe the AI system in enough detail that risks become visible. It covers purpose, data, models, users, stakeholders, deployment context, integrations, misuse scenarios, and limitations.',
      },
      { type: 'h2', text: 'Map outcomes' },
      {
        type: 'ul',
        items: [
          'Context of use is documented: purpose, users, and environment',
          'AI system is categorized: LLM, ML, CV, recommendation, agent, or third-party',
          'Capabilities, targeted users, and impacts are characterized',
          'Risks and benefits are mapped to specific outcomes',
          'Impacts to individuals, groups, communities, and society are characterized',
        ],
      },
      {
        type: 'callout',
        text: 'Save the assessment, then generate a risk. Open its entry in the Risk Register to record measurements. Saving a Map alone does not create risks.',
      },
    ],
  },
  {
    id: 'nist-measure',
    title: 'Measure - Quantifying identified risk',
    kicker: 'Use quantitative, qualitative, or mixed methods to assess risk.',
    body: [
      {
        type: 'p',
        text: 'Measure analyzes risks identified in Map. The MVP formula in OpenRMF AI is Severity = Impact x Probability, on a 5 x 5 matrix:',
      },
      {
        type: 'table',
        rows: [
          ['Severity', 'Range', 'Action'],
          ['Low', '1-4', 'Monitor or accept'],
          ['Medium', '5-9', 'Plan mitigation and review quarterly'],
          ['High', '10-16', 'Active mitigation and monthly review'],
          ['Critical', '17-25', 'Immediate treatment and executive escalation'],
        ],
      },
      {
        type: 'p',
        text: 'Measure also captures existing controls, residual risk, confidence level, detectability, and supporting evidence. The richer the measurement, the better Manage can prioritize.',
      },
    ],
  },
  {
    id: 'nist-manage',
    title: 'Manage - Treating risk',
    kicker: 'Decide, act, monitor, close.',
    body: [
      {
        type: 'p',
        text: 'Manage helps operationalize treatment. For each risk, choose one of five treatments:',
      },
      {
        type: 'fnGrid',
        items: [
          {
            title: 'Mitigate',
            tone: 'gov',
            description: 'Reduce probability or impact through controls.',
          },
          {
            title: 'Accept',
            tone: 'map',
            description: 'Risk is below tolerance, documented, and monitored.',
          },
          {
            title: 'Transfer',
            tone: 'measure',
            description: 'Use insurance or contractual transfer to a vendor.',
          },
          {
            title: 'Avoid',
            tone: 'avoid',
            description: 'Stop using the system or remove the risky feature.',
          },
          {
            title: 'Monitor',
            tone: 'manage',
            description: 'Watch for change without active treatment.',
          },
        ],
      },
      {
        type: 'p',
        text: 'In OpenRMF AI, treatments flow through a Kanban from New to Under Review, Plan Defined, In Mitigation, Waiting Evidence, Accepted or Mitigated, Monitoring, and Closed.',
      },
    ],
  },
  {
    id: 'nist-profiles',
    title: 'Profiles & maturity',
    kicker: 'Current to Target to Gap to Roadmap',
    body: [
      {
        type: 'p',
        text: "A Profile is the organization's selection of subcategories from the framework, plus a maturity score for each. NIST AI RMF profiles support both vertical-specific and risk-specific tailoring.",
      },
      { type: 'h2', text: 'The 0-5 maturity scale used in OpenRMF AI' },
      {
        type: 'table',
        rows: [
          ['Level', 'Label', 'Meaning'],
          ['0', 'Not implemented', 'Activity is not performed'],
          ['1', 'Planned', 'Documented intent, no execution yet'],
          ['2', 'Partially implemented', 'Performed inconsistently'],
          ['3', 'Implemented', 'Standardized with evidence available'],
          ['4', 'Monitored', 'Measured and reviewed periodically'],
          ['5', 'Optimized', 'Continuous improvement and automation'],
        ],
      },
      {
        type: 'callout',
        text: 'Evidence supports maturity claims at level 2 or above. Use the Evidence Center to attach documents, logs, screenshots, and approval records.',
      },
    ],
  },
  {
    id: 'use-profile',
    title: 'Defining your profile',
    kicker: 'Step 1 of the OpenRMF AI workflow',
    body: [
      {
        type: 'p',
        text: 'Open Org Profile from the sidebar. Start with the Current Profile tab and score each subcategory 0-5 against your existing reality. Avoid aspirational scoring here; the gap analysis depends on accuracy.',
      },
      { type: 'h2', text: 'Tips' },
      {
        type: 'ul',
        items: [
          'Score with the team responsible for the activity, not in isolation',
          'Attach evidence as you go for level 2 and above',
          'Record the reason for exclusions in your review notes',
          'Generate a current vs target report before your next review',
        ],
      },
    ],
  },
  {
    id: 'use-projects',
    title: 'Registering AI projects',
    kicker: 'Inventory your AI portfolio',
    body: [
      {
        type: 'p',
        text: 'Use AI Projects to create a new project. Capture type, owner, department, environment, and criticality. Every project becomes a target for Map.',
      },
    ],
  },
  {
    id: 'use-risks',
    title: 'Identifying & measuring risks',
    kicker: 'From Map to Manage in a few steps',
    body: [
      {
        type: 'p',
        text: 'Open the risk from the Risk Register, record a measurement, then create a linked action from the risk detail. Check its status in Manage. Closing an action is not the same as closing its risk.',
      },
    ],
  },
  {
    id: 'use-evidence',
    title: 'Attaching evidence',
    kicker: 'Evidence that supports review and traceability',
    body: [
      {
        type: 'p',
        text: 'Attach a URL or file to the relevant record. An admin or governance manager can approve or reject it. Only approved evidence expires automatically. Upload a replacement for expired evidence. The dashboard flags approved evidence due within 30 days.',
      },
    ],
  },
  {
    id: 'use-reports',
    title: 'Generating reports',
    kicker: 'PDF, Markdown, and JSON',
    body: [
      {
        type: 'p',
        text: 'For a treatment plan, first update the risk itself to Treatment planned or a later treatment state. Creating an action alone is not enough. Generate a report, select its saved row and wait for the preview. Use Download JSON or Download Markdown for data, or Print / Save PDF and choose Save as PDF in your browser. Regenerate the report after changes.',
      },
    ],
  },
  {
    id: 'api',
    title: 'REST API',
    kicker: 'Application integration reference',
    body: [
      {
        type: 'p',
        text: 'The base path is /api/v1. Use GET /auth/me to identify your memberships. Send X-Organization-ID for workspace requests. Cookie-authenticated writes also require X-CSRF-Token matching the openrmf_csrf cookie.',
      },
    ],
  },
  {
    id: 'roles',
    title: 'Roles & permissions',
    kicker: 'Five organization roles',
    body: [
      {
        type: 'p',
        text: 'Admins manage membership. Only admins and AI governance managers approve or reject evidence. To close an action, you need permission to edit actions and must be its owner or an admin.',
      },
    ],
  },
  {
    id: 'faq',
    title: 'FAQ',
    kicker: 'Common questions',
    body: [
      {
        type: 'p',
        text: 'Does OpenRMF AI replace independent review? No. This independent application supports record keeping. It does not certify compliance or replace model testing.',
      },
    ],
  },
];

export function DocsPage() {
  return (
    <section className="docs-page" aria-labelledby="docs-title">
      <header className="docs-page-header">
        <div>
          <p className="label">Documentation · v{version}</p>
          <h1 className="h1" id="docs-title">
            OpenRMF AI Docs
          </h1>
          <p className="docs-page-subtitle muted">
            Static guidance that supports implementation, helps operationalize
            NIST AI RMF workflows, and tracks risk management activities without
            promising official status.
          </p>
        </div>
      </header>

      <div className="docs-layout">
        <aside className="docs-sidebar" aria-label="Docs sections">
          {toc.map((group) => (
            <nav
              className="docs-toc-group"
              key={group.group}
              aria-label={group.group}
            >
              <p className="label docs-toc-label">{group.group}</p>
              {group.items.map((item) => (
                <a className="docs-toc-link" href={`#${item.id}`} key={item.id}>
                  {item.label}
                </a>
              ))}
            </nav>
          ))}
          <div className="docs-source-note card">
            <p className="mono dim">OPEN SOURCE</p>
            <p className="muted">
              Docs are static in the frontend and can be updated with the
              application code.
            </p>
          </div>
        </aside>

        <article tabIndex={0} className="docs-content">
          {sections.map((section) => (
            <DocSectionView key={section.id} section={section} />
          ))}
          <footer className="docs-footer">
            <span className="mono dim">LAST UPDATED - MAY 20 2026</span>
          </footer>
        </article>
      </div>
    </section>
  );
}

function DocSectionView({ section }: { section: DocSection }) {
  return (
    <section
      className="docs-section card"
      aria-labelledby={`${section.id}-title`}
      id={section.id}
    >
      <p className="label">{section.kicker}</p>
      <h2 className="docs-section-title" id={`${section.id}-title`}>
        {section.title}
      </h2>
      <div className="docs-blocks">
        {section.body.map((block, index) => (
          <ContentBlockView
            block={block}
            key={`${section.id}-${block.type}-${index}`}
          />
        ))}
      </div>
    </section>
  );
}

function ContentBlockView({ block }: { block: ContentBlock }) {
  if (block.type === 'p') {
    return <p>{block.text}</p>;
  }

  if (block.type === 'h2') {
    return <h3 className="h2">{block.text}</h3>;
  }

  if (block.type === 'ul') {
    return (
      <ul>
        {block.items.map((item) => (
          <li key={item}>{item}</li>
        ))}
      </ul>
    );
  }

  if (block.type === 'callout') {
    return (
      <div className="docs-callout">
        <span className="mono">NOTE</span>
        {block.text}
      </div>
    );
  }

  if (block.type === 'steps') {
    return (
      <ol className="docs-steps">
        {block.items.map((item) => (
          <li className="card" key={item.number}>
            <span className="docs-step-number">{item.number}</span>
            <span>
              <strong>{item.title}</strong>
              <small className="muted">{item.description}</small>
            </span>
          </li>
        ))}
      </ol>
    );
  }

  if (block.type === 'table') {
    const [head, ...rows] = block.rows;

    return (
      <div tabIndex={0} className="docs-table-card card">
        <table className="tbl">
          <thead>
            <tr>
              {head.map((cell) => (
                <th key={cell}>{cell}</th>
              ))}
            </tr>
          </thead>
          <tbody>
            {rows.map((row) => (
              <tr key={row.join('-')}>
                {row.map((cell, index) => (
                  <td
                    key={cell}
                    className={index === 0 ? 'docs-table-key' : undefined}
                  >
                    {cell}
                  </td>
                ))}
              </tr>
            ))}
          </tbody>
        </table>
      </div>
    );
  }

  return (
    <div className="docs-function-grid">
      {block.items.map((item) => (
        <div
          className={`docs-function-card docs-function-${item.tone}`}
          key={item.title}
        >
          <h3 className="h3">{item.title}</h3>
          <p className="muted">{item.description}</p>
        </div>
      ))}
    </div>
  );
}
