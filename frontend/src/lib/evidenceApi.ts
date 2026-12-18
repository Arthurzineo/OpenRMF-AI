import { apiClient } from './apiClient';

interface EvidenceAttachBase {
  description: string;
  evidenceType: string;
  name: string;
  relatedEntityId: string;
  relatedEntityType: string;
  validUntil?: string;
}

interface AttachEvidenceFileParams extends EvidenceAttachBase {
  file: File;
}

interface AttachEvidenceUrlParams extends EvidenceAttachBase {
  url: string;
}

export function evidenceFileFormData({
  description,
  evidenceType,
  file,
  name,
  relatedEntityId,
  relatedEntityType,
  validUntil,
}: AttachEvidenceFileParams) {
  const body = new FormData();
  body.set('related_entity_type', relatedEntityType);
  body.set('related_entity_id', relatedEntityId);
  body.set('evidence_type', evidenceType);
  if (name.trim()) {
    body.set('name', name.trim());
  }
  if (description.trim()) {
    body.set('description', description.trim());
  }
  if (validUntil?.trim()) {
    body.set('valid_until', validUntil.trim());
  }
  body.set('file', file);
  return body;
}

export function evidenceUrlPayload({
  description,
  evidenceType,
  name,
  relatedEntityId,
  relatedEntityType,
  url,
  validUntil,
}: AttachEvidenceUrlParams) {
  return {
    related_entity_type: relatedEntityType,
    related_entity_id: relatedEntityId,
    evidence_type: evidenceType,
    name: name.trim(),
    description: description.trim() || null,
    url: url.trim(),
    valid_until: validUntil?.trim() || null,
  };
}

export function attachEvidenceFile<TResponse = unknown>(
  params: AttachEvidenceFileParams,
) {
  return apiClient.post<TResponse>('/evidences', evidenceFileFormData(params));
}

export function attachEvidenceUrl<TResponse = unknown>(
  params: AttachEvidenceUrlParams,
) {
  return apiClient.post<TResponse>('/evidences', evidenceUrlPayload(params));
}
