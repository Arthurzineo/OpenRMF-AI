package main

type ItemSeed struct {
	Code     string
	Function string
	Category string
	Title    string
}

var initialProfileItemSeeds = []ItemSeed{
	{Code: "GV-1", Function: "govern", Category: "policy", Title: "A organização possui política formal para uso de IA."},
	{Code: "GV-2", Function: "govern", Category: "roles", Title: "Papéis e responsabilidades para IA estão definidos."},
	{Code: "GV-3", Function: "govern", Category: "approval", Title: "Existe processo de aprovação para novos projetos de IA."},
	{Code: "GV-4", Function: "govern", Category: "risk_appetite", Title: "Existe critério de risco aceitável para sistemas de IA."},
	{Code: "MP-1", Function: "map", Category: "purpose", Title: "Projetos de IA possuem finalidade documentada."},
	{Code: "MP-2", Function: "map", Category: "stakeholders", Title: "Stakeholders afetados são identificados."},
	{Code: "MP-3", Function: "map", Category: "data", Title: "Dados de entrada e saída são mapeados."},
	{Code: "MP-4", Function: "map", Category: "misuse", Title: "Cenários de uso indevido são identificados."},
	{Code: "ME-1", Function: "measure", Category: "risk_assessment", Title: "Riscos são avaliados por impacto e probabilidade."},
	{Code: "ME-2", Function: "measure", Category: "robustness", Title: "Testes de robustez são documentados."},
	{Code: "ME-3", Function: "measure", Category: "controls", Title: "Controles existentes são registrados."},
	{Code: "ME-4", Function: "measure", Category: "evidence", Title: "Evidências são associadas às avaliações."},
	{Code: "MN-1", Function: "manage", Category: "treatment_plan", Title: "Riscos possuem plano de tratamento."},
	{Code: "MN-2", Function: "manage", Category: "ownership", Title: "Riscos críticos possuem responsável e prazo."},
	{Code: "MN-3", Function: "manage", Category: "acceptance", Title: "Riscos aceitos são formalmente documentados."},
	{Code: "MN-4", Function: "manage", Category: "monitoring", Title: "Riscos residuais são monitorados."},
}
