package notebookexports

import (
	"bytes"
	"encoding/json"
	"fmt"
	"regexp"
	"strings"

	"go.laravel.com/auth"
	"go.laravel.com/model"
	"go.laravel.com/web"

	"github.com/appsyslab/ducklens/models"
	"github.com/appsyslab/ducklens/policies"
)

type storedCell struct {
	ID         string `json:"id"`
	Type       string `json:"type"`
	Source     string `json:"source"`
	Stdout     string `json:"stdout,omitempty"`
	ExecCount  int    `json:"exec_count,omitempty"`
}

var slugRe = regexp.MustCompile(`[^a-zA-Z0-9_-]+`)

func Show(r *web.Request) *web.Response {
	nb, err := model.FromRoute[models.Notebook](r, "notebook")
	if err != nil {
		return web.Fail(err)
	}
	if err := auth.Authorize(r, policies.AccessNotebook(&nb)); err != nil {
		return web.Fail(err)
	}

	var cells []storedCell
	_ = json.Unmarshal([]byte(nb.CellsJSON), &cells)

	ipynbCells := make([]map[string]any, 0, len(cells))
	for i, c := range cells {
		cellID := c.ID
		if cellID == "" {
			cellID = fmt.Sprintf("cell-%d", i+1)
		}

		if c.Type == "markdown" {
			ipynbCells = append(ipynbCells, map[string]any{
				"id":        cellID,
				"cell_type": "markdown",
				"metadata":  map[string]any{},
				"source":    splitSourceLines(c.Source),
			})
			continue
		}

		src := c.Source
		if c.Type == "sql" {
			escaped := strings.ReplaceAll(src, `"""`, `\"\"\"`)
			src = fmt.Sprintf("import duckdb\nduckdb.sql(\"\"\"\n%s\n\"\"\").show()", escaped)
		}

		outputs := make([]map[string]any, 0)
		if strings.TrimSpace(c.Stdout) != "" {
			outputs = append(outputs, map[string]any{
				"output_type": "stream",
				"name":        "stdout",
				"text":        splitSourceLines(c.Stdout),
			})
		}

		var execCount any = nil
		if c.ExecCount > 0 {
			execCount = c.ExecCount
		}

		ipynbCells = append(ipynbCells, map[string]any{
			"id":              cellID,
			"cell_type":       "code",
			"execution_count": execCount,
			"metadata": map[string]any{
				"duckdb_query_cell_type": c.Type,
			},
			"outputs": outputs,
			"source":  splitSourceLines(src),
		})
	}

	doc := map[string]any{
		"nbformat":       4,
		"nbformat_minor": 5,
		"metadata": map[string]any{
			"kernelspec": map[string]any{
				"display_name": "Python 3 (DuckDB)",
				"language":     "python",
				"name":         "python3",
			},
			"language_info": map[string]any{
				"name": "python",
			},
		},
		"cells": ipynbCells,
	}

	payload, err := json.MarshalIndent(doc, "", "  ")
	if err != nil {
		return web.Fail(err)
	}

	slug := strings.Trim(slugRe.ReplaceAllString(strings.ToLower(nb.Name), "_"), "_")
	if slug == "" {
		slug = "notebook"
	}

	return web.Attachment(slug+".ipynb", bytes.NewReader(payload))
}

func splitSourceLines(s string) []string {
	if s == "" {
		return []string{}
	}
	lines := strings.Split(s, "\n")
	out := make([]string, len(lines))
	for i, line := range lines {
		if i < len(lines)-1 {
			out[i] = line + "\n"
		} else {
			out[i] = line
		}
	}
	return out
}
