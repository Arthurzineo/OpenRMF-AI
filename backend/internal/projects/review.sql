WITH p AS (
 SELECT * FROM ai_projects WHERE organization_id=$1 AND id=$2
), policy AS (
 SELECT * FROM governance_items WHERE organization_id=$1 AND status='active'
), appetite AS (
 SELECT min(severity_limit) AS threshold FROM policy WHERE type='risk_appetite' AND severity_limit>0
), context_map AS (
 SELECT * FROM map_assessments WHERE organization_id=$1 AND project_id=$2 AND status!='replaced'
 ORDER BY created_at DESC,id DESC LIMIT 1
), measured AS (
 SELECT r.id,r.title,r.status,r.updated_at,r.severity,m.id measurement,m.residual_score,m.inherent_score,m.updated_at measured_at
 FROM risks r LEFT JOIN LATERAL (
 SELECT * FROM risk_measurements WHERE organization_id=$1 AND risk_id=r.id ORDER BY created_at DESC,id DESC LIMIT 1
 ) m ON true WHERE r.organization_id=$1 AND r.project_id=$2
), proof AS (
 SELECT id,updated_at,valid_until FROM evidences WHERE organization_id=$1 AND related_entity_type='project'
 AND related_entity_id=$2 AND review_status='approved' AND reviewed_by<>uploaded_by
 AND (valid_until IS NULL OR valid_until>=current_date)
), history AS (
 SELECT * FROM project_reviews WHERE organization_id=$1 AND project_id=$2
), open_incidents AS (
 SELECT i.* FROM history i WHERE i.kind='incident' AND NOT EXISTS(
 SELECT FROM history h WHERE h.kind='resolve' AND h.details->>'reference'=i.id::text)
), latest_tests AS (
 SELECT DISTINCT ON (details->>'dimension') * FROM history WHERE kind='test'
 ORDER BY details->>'dimension',seq DESC
), last_decision AS (
 SELECT * FROM history WHERE kind IN ('submit','approve','reject','suspend') ORDER BY seq DESC LIMIT 1
), basis AS (
 SELECT encode(sha256(convert_to(jsonb_build_array(
 (SELECT to_jsonb(p)-'status'-'environment'-'updated_at'-'retirement_approved_at'-'retirement_approved_by' FROM p),
 (SELECT jsonb_agg(jsonb_build_array(id,updated_at) ORDER BY id) FROM policy),
 (SELECT to_jsonb(context_map) FROM context_map),
 (SELECT jsonb_agg(measured ORDER BY id) FROM measured),
 (SELECT jsonb_agg(proof ORDER BY id) FROM proof),
 (SELECT jsonb_agg(jsonb_build_array(id,updated_at) ORDER BY id) FROM project_suppliers WHERE organization_id=$1 AND project_id=$2),
 (SELECT max(seq) FROM history WHERE kind IN ('incident','investigate','resolve','test'))
 )::text,'UTF8')),'hex') AS fingerprint
)
SELECT jsonb_build_object(
 'controlled',EXISTS(SELECT FROM release_controls WHERE organization_id=$1),
 'threshold',coalesce(threshold,0),'status',p.status,'owner',p.owner_user_id,
 'fingerprint',basis.fingerprint,
 'map_ready',EXISTS(SELECT FROM context_map WHERE status IN ('completed','approved') AND btrim(purpose)<>'' AND btrim(context_of_use)<>'' AND btrim(potential_impacts)<>'' AND btrim(human_oversight)<>'' AND btrim(known_limitations)<>'' AND btrim(expected_benefits)<>'' AND btrim(non_ai_alternatives)<>'' AND btrim(indirectly_affected_users)<>'' ),
 'proof_ready',EXISTS(SELECT FROM proof),
 'measured',EXISTS(SELECT FROM measured) AND NOT EXISTS(SELECT FROM measured WHERE residual_score IS NULL OR inherent_score IS NULL),
 'above',EXISTS(SELECT FROM measured WHERE residual_score>threshold),
 'risks',coalesce((SELECT jsonb_agg(measured ORDER BY id) FROM measured),'[]'::jsonb),
 'incidents',coalesce((SELECT jsonb_agg(jsonb_build_object('id',id,'details',details,'due_at',due_at,'overdue',due_at<now(),
 'investigated',EXISTS(SELECT FROM history h WHERE h.kind='investigate' AND h.details->>'reference'=i.id::text)) ORDER BY seq) FROM open_incidents i),'[]'::jsonb),
 'tests',coalesce((SELECT jsonb_agg(jsonb_build_object('actor',actor_id,'details',details)) FROM latest_tests),'[]'::jsonb),
 'decision',(SELECT jsonb_build_object('kind',kind,'id',id,'actor',actor_id,'due_at',due_at,'details',details,
 'current',snapshot=basis.fingerprint AND due_at>now()) FROM last_decision),
 'history',coalesce((SELECT jsonb_agg(h ORDER BY h.seq DESC) FROM
 (SELECT id,seq,kind,actor_id,details,created_at,due_at FROM history ORDER BY seq DESC LIMIT 50) h),'[]'::jsonb)
) FROM p CROSS JOIN appetite CROSS JOIN basis
