package terraform

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	gplog "github.com/apavanello/guided-project/internal/log"
	tpl "github.com/apavanello/guided-project/internal/template"
)

// Resource represents a single infrastructure resource from aws-infra-resources.json.
type Resource struct {
	ResourceType string                 `json:"resource_type"`
	Name         string                 `json:"name"`
	Properties   map[string]interface{} `json:"properties,omitempty"`
}

// LoadInfraResources reads and parses the aws-infra-resources.json file.
func LoadInfraResources(path string) ([]Resource, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, fmt.Errorf("reading infra resources %s: %w", path, err)
	}

	var resources []Resource
	if err := json.Unmarshal(data, &resources); err != nil {
		return nil, fmt.Errorf("parsing infra resources: %w", err)
	}

	return resources, nil
}

// resourceTypeToModule maps AWS resource types to Terraform module directory names.
var resourceTypeToModule = map[string]string{
	"aws_lambda_function":         "lambda",
	"aws_dynamodb_table":          "dynamodb",
	"aws_rds_cluster":             "rds-aurora",
	"aws_sqs_queue":               "sqs",
	"aws_sns_topic":               "sns",
	"aws_api_gateway_rest_api":    "api-gateway",
	"aws_apigatewayv2_api":        "api-gateway",
	"aws_s3_bucket":               "s3",
	"aws_ecs_service":             "ecs",
	"aws_ecs_cluster":             "ecs",
	"aws_eks_cluster":             "eks",
	"aws_cloudfront_distribution": "cloudfront",
	"aws_lb":                      "alb",
	"aws_elasticache_cluster":     "elasticache",
	"aws_sqs_queue_fifo":          "sqs",
	"aws_eventbridge_rule":        "eventbridge",
}

// Generate creates the Terraform directory structure from infra resources.
func Generate(resources []Resource, templatesDir, outputDir, projectName, awsRegion string) error {
	tfDir := filepath.Join(outputDir, "terraform")
	modulesDir := filepath.Join(tfDir, "modules")

	if err := os.MkdirAll(modulesDir, 0755); err != nil {
		return fmt.Errorf("creating terraform directory: %w", err)
	}

	var moduleRefs []moduleRef
	var missingModules []string

	for _, res := range resources {
		moduleName, ok := resourceTypeToModule[res.ResourceType]
		if !ok {
			gplog.Warnf("No Terraform module mapping for resource type %s, skipping", res.ResourceType)
			missingModules = append(missingModules, res.ResourceType)
			continue
		}

		// Source module path in templates repo
		srcModulePath := filepath.Join(templatesDir, "terraform", "modules", moduleName)

		// Check if module template exists
		if _, err := os.Stat(srcModulePath); os.IsNotExist(err) {
			gplog.Warnf("Terraform module template not found: %s", srcModulePath)
			missingModules = append(missingModules, moduleName)
			continue
		}

		// Destination for this resource's module
		destModulePath := filepath.Join(modulesDir, res.Name)

		// Copy module template
		if err := tpl.CopyBoilerplate(srcModulePath, destModulePath); err != nil {
			return fmt.Errorf("copying Terraform module %s: %w", moduleName, err)
		}

		// Replace variables in the copied module
		vars := map[string]string{
			"project_name":  projectName,
			"resource_name": res.Name,
			"aws_region":    awsRegion,
		}

		// Add properties as variables
		for k, v := range res.Properties {
			vars[k] = fmt.Sprintf("%v", v)
		}

		if err := tpl.ReplaceVariables(destModulePath, vars); err != nil {
			return fmt.Errorf("replacing variables in module %s: %w", res.Name, err)
		}

		moduleRefs = append(moduleRefs, moduleRef{
			Name:   res.Name,
			Source: fmt.Sprintf("./modules/%s", res.Name),
		})
	}

	// Generate root files
	if err := generateMainTF(tfDir, moduleRefs); err != nil {
		return err
	}

	if err := generateProvidersTF(tfDir, awsRegion); err != nil {
		return err
	}

	if err := generateVariablesTF(tfDir, projectName, awsRegion); err != nil {
		return err
	}

	if err := generateBackendTF(tfDir, projectName); err != nil {
		return err
	}

	// Log warnings about missing modules
	if len(missingModules) > 0 {
		gplog.Warnf("Missing Terraform modules (skipped): %v", missingModules)
	}

	return nil
}

type moduleRef struct {
	Name   string
	Source string
}

func generateMainTF(tfDir string, modules []moduleRef) error {
	var sb strings.Builder

	sb.WriteString("# Guided Project - Auto-generated Terraform\n")
	sb.WriteString("# Do not edit manually - regenerate using guided-project\n\n")

	for _, m := range modules {
		sb.WriteString(fmt.Sprintf("module \"%s\" {\n", m.Name))
		sb.WriteString(fmt.Sprintf("  source = \"%s\"\n\n", m.Source))
		sb.WriteString(fmt.Sprintf("  project_name = var.project_name\n"))
		sb.WriteString(fmt.Sprintf("  environment  = var.environment\n"))
		sb.WriteString("}\n\n")
	}

	path := filepath.Join(tfDir, "main.tf")
	return os.WriteFile(path, []byte(sb.String()), 0644)
}

func generateProvidersTF(tfDir, awsRegion string) error {
	content := fmt.Sprintf(`terraform {
  required_version = ">= 1.5.0"

  required_providers {
    aws = {
      source  = "hashicorp/aws"
      version = "~> 5.0"
    }
  }
}

provider "aws" {
  region = var.aws_region

  default_tags {
    tags = {
      Project     = var.project_name
      Environment = var.environment
      ManagedBy   = "terraform"
      CreatedBy   = "guided-project"
    }
  }
}
`, awsRegion)

	path := filepath.Join(tfDir, "providers.tf")
	return os.WriteFile(path, []byte(content), 0644)
}

func generateVariablesTF(tfDir, projectName, awsRegion string) error {
	content := fmt.Sprintf(`variable "project_name" {
  description = "Name of the project"
  type        = string
  default     = "%s"
}

variable "aws_region" {
  description = "AWS region"
  type        = string
  default     = "%s"
}

variable "environment" {
  description = "Environment (dev, staging, production)"
  type        = string
  default     = "dev"
}
`, projectName, awsRegion)

	path := filepath.Join(tfDir, "variables.tf")
	return os.WriteFile(path, []byte(content), 0644)
}

func generateBackendTF(tfDir, projectName string) error {
	content := fmt.Sprintf(`# Uncomment and configure for remote state
# terraform {
#   backend "s3" {
#     bucket         = "terraform-state-%s"
#     key            = "%s/terraform.tfstate"
#     region         = "us-east-1"
#     encrypt        = true
#     dynamodb_table = "terraform-locks"
#   }
# }
`, projectName, projectName)

	path := filepath.Join(tfDir, "backend.tf")
	return os.WriteFile(path, []byte(content), 0644)
}
