package template

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"

	"github.com/apavanello/guided-project/internal/i18n"
	"github.com/apavanello/guided-project/internal/llm"
	gplog "github.com/apavanello/guided-project/internal/log"
	"github.com/apavanello/guided-project/internal/ui"
)

// SelectBoilerplate uses the AI to select the best boilerplate for the project.
// Returns the language ID and compute type (e.g. "go", "lambda").
func SelectBoilerplate(ctx context.Context, client llm.Client, index *RootIndex, language string, archDescription string) (string, string, error) {
	// Map user-facing language to index ID
	langID := mapLanguageToID(language)

	langEntry, err := index.FilterByLanguage(langID)
	if err != nil {
		return "", "", fmt.Errorf("language %q not available in templates: %w", language, err)
	}

	// Build prompt for AI to select compute type
	var sb strings.Builder
	sb.WriteString("Based on the architecture defined for this project, select the most appropriate compute/deployment option.\n\n")
	sb.WriteString(fmt.Sprintf("Language: %s\n", langEntry.Name))
	sb.WriteString("Available options:\n")
	for _, opt := range langEntry.ComputeOptions {
		sb.WriteString(fmt.Sprintf("- %s\n", opt))
	}
	sb.WriteString("\nArchitecture context:\n")
	sb.WriteString(archDescription)
	sb.WriteString("\n\nRespond with ONLY the compute option name (e.g. 'lambda', 'ecs', 'eks'). Nothing else.")

	messages := []llm.Message{
		{Role: "system", Content: "You are an architecture assistant. Respond with ONLY the compute option name, nothing else."},
		{Role: "user", Content: sb.String()},
	}

	resp, err := client.Chat(ctx, messages)
	if err != nil {
		return "", "", fmt.Errorf("AI selection failed: %w", err)
	}

	compute := strings.TrimSpace(strings.ToLower(resp.Content))

	// Validate the selection
	valid := false
	for _, opt := range langEntry.ComputeOptions {
		if strings.EqualFold(compute, opt) {
			compute = opt
			valid = true
			break
		}
	}

	if !valid {
		// Default to first option
		gplog.Warnf("AI selected invalid compute %q, defaulting to %s", compute, langEntry.ComputeOptions[0])
		compute = langEntry.ComputeOptions[0]
	}

	gplog.Infof("Selected boilerplate: %s/%s", langID, compute)
	return langID, compute, nil
}

// GenerateVariables sends the boilerplate files to the AI and gets back a template-variables.json.
func GenerateVariables(ctx context.Context, client llm.Client, manifest *Manifest, fileContents map[string]string, projectName, language, awsRegion string) (*TemplateVariables, error) {
	// Build the prompt
	var sb strings.Builder
	sb.WriteString("You are reading template files for a boilerplate code project. These files contain placeholders in the format {{variable_name}}.\n\n")
	sb.WriteString("DO NOT modify any of the template files. Your ONLY job is to generate the correct values for each variable.\n\n")
	sb.WriteString(fmt.Sprintf("Project context:\n- Project name: %s\n- Language: %s\n- AWS Region: %s\n\n", projectName, language, awsRegion))

	sb.WriteString("Variables defined in the manifest:\n")
	for _, v := range manifest.Variables {
		sb.WriteString(fmt.Sprintf("- %s: %s\n", v.Name, v.Description))
	}

	sb.WriteString("\nTemplate files (READ-ONLY):\n")
	for filename, content := range fileContents {
		sb.WriteString(fmt.Sprintf("\n--- FILE: %s ---\n%s\n--- END FILE ---\n", filename, content))
	}

	sb.WriteString("\n\nGenerate a JSON object with the following structure (ONLY JSON, no other text):\n")
	sb.WriteString(fmt.Sprintf(`{"boilerplate": "%s/%s", "variables": {"variable_name": "value", ...}}`, manifest.Language, manifest.Compute))

	messages := []llm.Message{
		{Role: "system", Content: "You are a template variable resolver. Respond with ONLY a valid JSON object, no markdown fences, no explanation."},
		{Role: "user", Content: sb.String()},
	}

	fmt.Printf("\n%s🤖%s %s\n", ui.Blue, ui.Reset, i18n.T("stage.boilerplate_select"))

	resp, err := client.Chat(ctx, messages)
	if err != nil {
		return nil, fmt.Errorf("AI variable generation failed: %w", err)
	}

	// Parse JSON response
	responseText := strings.TrimSpace(resp.Content)

	// Strip markdown code fences if present
	responseText = stripJSONFences(responseText)

	var vars TemplateVariables
	if err := json.Unmarshal([]byte(responseText), &vars); err != nil {
		return nil, fmt.Errorf("parsing AI response as JSON: %w\nResponse was: %s", err, responseText)
	}

	// Validate all manifest variables are present
	for _, v := range manifest.Variables {
		if _, ok := vars.Variables[v.Name]; !ok {
			gplog.Warnf("AI did not provide value for variable %q, using default", v.Name)
			if vars.Variables == nil {
				vars.Variables = make(map[string]string)
			}
			// Use project name as default for unknown variables
			vars.Variables[v.Name] = projectName
		}
	}

	return &vars, nil
}

func mapLanguageToID(language string) string {
	mapping := map[string]string{
		"go":      "go",
		"python":  "python",
		"java 11": "java-11",
		"java 21": "java-21",
	}
	return mapping[strings.ToLower(language)]
}

func stripJSONFences(s string) string {
	s = strings.TrimPrefix(s, "```json")
	s = strings.TrimPrefix(s, "```")
	s = strings.TrimSuffix(s, "```")
	return strings.TrimSpace(s)
}
