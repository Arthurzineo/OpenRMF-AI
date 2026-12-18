CREATE TABLE profile_items (
  id                UUID PRIMARY KEY DEFAULT gen_random_uuid(),
  organization_id   UUID NOT NULL REFERENCES organizations(id) ON DELETE CASCADE,
  function          TEXT NOT NULL CHECK (function IN ('govern','map','measure','manage')),
  category          TEXT,
  code              TEXT,
  title             TEXT NOT NULL,
  description       TEXT,
  current_level     INT CHECK (current_level BETWEEN 0 AND 5),
  target_level      INT CHECK (target_level BETWEEN 0 AND 5),
  priority          TEXT CHECK (priority IN ('low','medium','high','critical')),
  owner_user_id     UUID REFERENCES users(id),
  due_date          DATE,
  status            TEXT CHECK (status IN ('not_started','in_progress','implemented','monitoring','closed','not_applicable')),
  evidence_required BOOLEAN NOT NULL DEFAULT false,
  created_at        TIMESTAMPTZ NOT NULL DEFAULT now(),
  updated_at        TIMESTAMPTZ NOT NULL DEFAULT now()
);
CREATE INDEX idx_profile_items_org_function ON profile_items(organization_id, function);
