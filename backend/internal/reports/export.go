package reports

import (
	"bytes"
	"embed"
	"encoding/json"
	"fmt"
	"sort"
	"strings"
	"text/template"
	"time"
)

//go:embed templates/*.md.tmpl
var reportTemplateFS embed.FS

const defaultMarkdownTemplate = "default.md.tmpl"

var markdownTemplateFiles = map[ReportType]string{
	ReportTypeOrganizationalMaturity: "organizational_maturity.md.tmpl",
	ReportTypeCurrentVsTarget:        "current_vs_target.md.tmpl",
	ReportTypeGapAnalysis:            "gap_analysis.md.tmpl",
	ReportTypeAIProject:              "ai_project.md.tmpl",
	ReportTypeRiskRegister:           "risk_register.md.tmpl",
	ReportTypeRiskTreatmentPlan:      "risk_treatment_plan.md.tmpl",
	ReportTypePendingEvidence:        "pending_evidence.md.tmpl",
}

var markdownRequiredContent = map[ReportType][]string{
	ReportTypeOrganizationalMaturity: {"maturity"},
	ReportTypeCurrentVsTarget:        {"by_function"},
	ReportTypeGapAnalysis:            {"gaps", "counts"},
	ReportTypeAIProject:              {"project", "risks", "evidences"},
	ReportTypeRiskRegister:           {"risks"},
	ReportTypeRiskTreatmentPlan:      {"risks"},
	ReportTypePendingEvidence:        {"items"},
}

type ExportResponse struct {
	ID          string          `json:"id"`
	Type        string          `json:"type"`
	Name        string          `json:"name"`
	Parameters  json.RawMessage `json:"parameters"`
	Content     json.RawMessage `json:"content"`
	GeneratedBy *string         `json:"generated_by,omitempty"`
	GeneratedAt string          `json:"generated_at"`
}

type markdownData struct {
	ID            string
	Title         string
	Type          string
	GeneratedAt   string
	Content       map[string]any
	SortedContent []markdownKV
}

type markdownKV struct {
	Key   string
	Value any
}

func ToExportResponse(report *Report) ExportResponse {
	var generatedBy *string
	if report.GeneratedBy != nil {
		value := report.GeneratedBy.String()
		generatedBy = &value
	}
	return ExportResponse{
		ID:          report.ID.String(),
		Type:        string(report.Type),
		Name:        report.Name,
		Parameters:  normalizedRawJSON(report.Parameters),
		Content:     normalizedRawJSON(report.Content),
		GeneratedBy: generatedBy,
		GeneratedAt: report.GeneratedAt.Format(timestampLayout),
	}
}

func RenderMarkdown(report *Report) (string, error) {
	content := map[string]any{}
	if len(report.Content) > 0 {
		if err := json.Unmarshal(report.Content, &content); err != nil {
			content = map[string]any{
				"raw_content": string(report.Content),
			}
		}
	}

	data := markdownData{
		ID:            report.ID.String(),
		Title:         markdownText(report.Name),
		Type:          string(report.Type),
		GeneratedAt:   report.GeneratedAt.Format(timestampLayout),
		Content:       content,
		SortedContent: sortedContent(content),
	}

	templateName := templateNameForReport(report.Type, content)
	rendered, err := executeMarkdownTemplate(templateName, data)
	if err != nil && templateName != defaultMarkdownTemplate {
		rendered, err = executeMarkdownTemplate(defaultMarkdownTemplate, data)
	}
	if err != nil {
		return "", err
	}
	return strings.TrimSpace(rendered) + "\n", nil
}

func templateNameForReport(reportType ReportType, content map[string]any) string {
	name, ok := markdownTemplateFiles[reportType]
	if !ok {
		return defaultMarkdownTemplate
	}
	for _, key := range markdownRequiredContent[reportType] {
		if _, ok := content[key]; !ok {
			return defaultMarkdownTemplate
		}
	}
	return name
}

func executeMarkdownTemplate(name string, data markdownData) (string, error) {
	tmpl, err := template.New(name).Funcs(markdownTemplateFuncs()).ParseFS(reportTemplateFS, "templates/"+name)
	if err != nil {
		return "", err
	}
	var buf bytes.Buffer
	if err := tmpl.ExecuteTemplate(&buf, name, data); err != nil {
		return "", err
	}
	return buf.String(), nil
}

func markdownTemplateFuncs() template.FuncMap {
	return template.FuncMap{
		"get":        getMapValue,
		"list":       templateList,
		"map":        asMap,
		"text":       markdownText,
		"date":       markdownDate,
		"dump":       markdownDump,
		"sortedKeys": sortedKeys,
	}
}

func normalizedRawJSON(value json.RawMessage) json.RawMessage {
	if len(value) == 0 {
		return json.RawMessage("{}")
	}
	return value
}

func sortedContent(content map[string]any) []markdownKV {
	keys := sortedKeys(content)
	items := make([]markdownKV, 0, len(keys))
	for _, key := range keys {
		items = append(items, markdownKV{Key: key, Value: content[key]})
	}
	return items
}

func sortedKeys(value map[string]any) []string {
	keys := make([]string, 0, len(value))
	for key := range value {
		keys = append(keys, key)
	}
	sort.Strings(keys)
	return keys
}

func getMapValue(value any, key string) any {
	if value == nil {
		return nil
	}
	if typed, ok := value.(map[string]any); ok {
		return typed[key]
	}
	return nil
}

func asMap(value any) map[string]any {
	if typed, ok := value.(map[string]any); ok {
		return typed
	}
	return nil
}

func asList(value any) []any {
	switch typed := value.(type) {
	case []any:
		return typed
	case nil:
		return nil
	default:
		return []any{typed}
	}
}

func templateList(values ...any) []any {
	if len(values) == 1 {
		return asList(values[0])
	}
	return values
}

// A free-text value must not create table cells, new blocks or embedded links.
var markdownField = strings.NewReplacer("\\", "\\\\", "\r\n", " ", "\n", " ", "\r", " ", "|", "\\|", "[", "\\[", "]", "\\]", "<", "&lt;", ">", "&gt;", "*", "\\*", "\x60", "\\\x60")

func markdownText(value any) string {
	if value == nil {
		return "-"
	}
	switch typed := value.(type) {
	case string:
		if strings.TrimSpace(typed) == "" {
			return "-"
		}
		return markdownField.Replace(typed)
	case *string:
		if typed == nil || strings.TrimSpace(*typed) == "" {
			return "-"
		}
		return markdownField.Replace(*typed)
	case bool:
		if typed {
			return "true"
		}
		return "false"
	case time.Time:
		return typed.Format(timestampLayout)
	default:
		return fmt.Sprint(typed)
	}
}

func markdownDate(value any) string {
	if value == nil {
		return "-"
	}
	if typed, ok := value.(time.Time); ok {
		return typed.Format("2006-01-02")
	}
	text := markdownText(value)
	if parsed, err := time.Parse(time.RFC3339, text); err == nil {
		return parsed.Format("2006-01-02")
	}
	return text
}

func markdownDump(value any) string {
	encoded, err := json.MarshalIndent(value, "", "  ")
	if err != nil {
		return markdownText(value)
	}
	return string(encoded)
}
