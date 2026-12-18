-- Supplier inventory is project-scoped and retained when a relationship ends.
ALTER TABLE ai_projects ADD CONSTRAINT ai_projects_org_id_unique UNIQUE (organization_id, id);

CREATE TABLE project_suppliers (
  id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
  organization_id UUID NOT NULL,
  project_id UUID NOT NULL,
  name TEXT NOT NULL CHECK (length(btrim(name)) BETWEEN 1 AND 200),
  component TEXT NOT NULL CHECK (length(btrim(component)) BETWEEN 1 AND 200),
  purpose TEXT NOT NULL CHECK (length(btrim(purpose)) BETWEEN 1 AND 2000),
  data_access TEXT NOT NULL CHECK (data_access IN ('none', 'metadata', 'personal', 'sensitive')),
  criticality TEXT NOT NULL CHECK (criticality IN ('low', 'medium', 'high', 'critical')),
  contingency_plan TEXT NOT NULL DEFAULT '' CHECK (length(contingency_plan) <= 4000),
  exit_plan TEXT NOT NULL DEFAULT '' CHECK (length(exit_plan) <= 4000),
  status TEXT NOT NULL DEFAULT 'active' CHECK (status IN ('active', 'ended')),
  created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
  updated_at TIMESTAMPTZ NOT NULL DEFAULT now(),
  FOREIGN KEY (organization_id, project_id) REFERENCES ai_projects (organization_id, id) ON DELETE CASCADE,
  CONSTRAINT project_suppliers_contingency_required CHECK (
    criticality NOT IN ('high', 'critical') OR length(btrim(contingency_plan)) > 0
  ),
  CONSTRAINT project_suppliers_exit_required CHECK (
    status <> 'ended' OR length(btrim(exit_plan)) > 0
  )
);
CREATE INDEX idx_project_suppliers_project ON project_suppliers (organization_id, project_id, created_at DESC, id);

-- Prevent out-of-band writes from mutating retired projects or ended records.
-- Locking the parent also serializes supplier changes with retirement execution.
CREATE FUNCTION guard_project_supplier_lifecycle() RETURNS trigger
LANGUAGE plpgsql AS $$
DECLARE parent_status TEXT;
BEGIN
  SELECT status INTO parent_status FROM ai_projects
    WHERE organization_id = NEW.organization_id AND id = NEW.project_id FOR UPDATE;
  IF parent_status = 'retired' THEN
    RAISE EXCEPTION 'retired project supplier inventory is immutable';
  END IF;
  IF TG_OP = 'UPDATE' AND OLD.status = 'ended' THEN
    RAISE EXCEPTION 'ended supplier record is immutable';
  END IF;
  RETURN NEW;
END;
$$;

CREATE TRIGGER trg_guard_project_supplier_lifecycle
BEFORE INSERT OR UPDATE ON project_suppliers
FOR EACH ROW EXECUTE FUNCTION guard_project_supplier_lifecycle();

-- Any supplier-context change invalidates a previously approved retirement
-- decision. The project audit trigger records the invalidation atomically.
CREATE FUNCTION invalidate_retirement_on_supplier_change() RETURNS trigger
LANGUAGE plpgsql AS $$
BEGIN
  UPDATE ai_projects
  SET retirement_approved_by = NULL, retirement_approved_at = NULL
  WHERE organization_id = NEW.organization_id AND id = NEW.project_id
    AND retirement_approved_at IS NOT NULL AND status <> 'retired';
  RETURN NEW;
END;
$$;

CREATE TRIGGER trg_invalidate_retirement_on_supplier_change
AFTER INSERT OR UPDATE ON project_suppliers
FOR EACH ROW EXECUTE FUNCTION invalidate_retirement_on_supplier_change();
