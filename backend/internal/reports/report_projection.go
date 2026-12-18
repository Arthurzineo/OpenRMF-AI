package reports

// Report projections are explicit to keep newly added database columns out of
// persisted/exported reports until their disclosure is reviewed deliberately.
const projectJSONProjection = `jsonb_build_object(
	'id',p.id,'organization_id',p.organization_id,'name',p.name,
	'description',p.description,'owner_user_id',p.owner_user_id,'department',p.department,
	'ai_type',p.ai_type,'model_name',p.model_name,'provider',p.provider,'purpose',p.purpose,
	'input_data',p.input_data,'output_data',p.output_data,'affected_users',p.affected_users,
	'environment',p.environment,'status',p.status,'criticality',p.criticality,
	'retirement_communication_plan',p.retirement_communication_plan,
	'retirement_rollback_plan',p.retirement_rollback_plan,
	'retirement_retention_plan',p.retirement_retention_plan,
	'retirement_approved_by',p.retirement_approved_by,
	'retirement_approved_at',p.retirement_approved_at,
	'retirement_executed_by',p.retirement_executed_by,
	'retirement_executed_at',p.retirement_executed_at,
	'created_at',p.created_at,'updated_at',p.updated_at)`

const mapAssessmentJSONProjection = `jsonb_build_object(
	'id',m.id,'organization_id',m.organization_id,'project_id',m.project_id,
	'purpose',m.purpose,'context_of_use',m.context_of_use,
	'expected_benefits',m.expected_benefits,'non_ai_alternatives',m.non_ai_alternatives,
	'direct_users',m.direct_users,'indirectly_affected_users',m.indirectly_affected_users,
	'internal_stakeholders',m.internal_stakeholders,'external_stakeholders',m.external_stakeholders,
	'input_data_description',m.input_data_description,'output_data_description',m.output_data_description,
	'personal_data',m.personal_data,'sensitive_data',m.sensitive_data,
	'external_dependencies',m.external_dependencies,'vendors',m.vendors,'integrations',m.integrations,
	'known_limitations',m.known_limitations,'misuse_scenarios',m.misuse_scenarios,
	'potential_impacts',m.potential_impacts,'human_oversight',m.human_oversight,
	'documentation_status',m.documentation_status,'status',m.status,
	'created_at',m.created_at,'updated_at',m.updated_at)`

const managementActionJSONProjection = `jsonb_build_object(
	'id',a.id,'organization_id',a.organization_id,'risk_id',a.risk_id,
	'profile_item_id',a.profile_item_id,'title',a.title,'description',a.description,
	'treatment_decision',a.treatment_decision,'owner_user_id',a.owner_user_id,
	'due_date',CASE WHEN a.due_date IS NULL THEN NULL ELSE to_char(a.due_date,'YYYY-MM-DD') || 'T00:00:00Z' END,
	'priority',a.priority,'status',a.status,'expected_evidence',a.expected_evidence,
	'residual_risk_notes',a.residual_risk_notes,'created_at',a.created_at,'updated_at',a.updated_at)`

const evidenceJSONProjection = `jsonb_build_object(
	'id',e.id,'organization_id',e.organization_id,
	'related_entity_type',e.related_entity_type,'related_entity_id',e.related_entity_id,
	'evidence_type',e.evidence_type,'file_path',e.file_path,'file_name',e.file_name,
	'mime_type',e.mime_type,'file_size_bytes',e.file_size_bytes,'url',e.url,
	'description',e.description,'review_status',e.review_status,
	'uploaded_by',e.uploaded_by,'reviewed_by',e.reviewed_by,'reviewed_at',e.reviewed_at,
	'created_at',e.created_at,'updated_at',e.updated_at)`

const profileItemJSONProjection = `jsonb_build_object(
	'id',p.id,'organization_id',p.organization_id,'function',p.function,
	'category',p.category,'code',p.code,'title',p.title,'description',p.description,
	'current_level',p.current_level,'target_level',p.target_level,
	'priority',p.priority,'plan_notes',p.plan_notes,'owner_user_id',p.owner_user_id,
	'due_date',CASE WHEN p.due_date IS NULL THEN NULL ELSE to_char(p.due_date,'YYYY-MM-DD') || 'T00:00:00Z' END,
	'status',p.status,'evidence_required',p.evidence_required,
	'created_at',p.created_at,'updated_at',p.updated_at)`
