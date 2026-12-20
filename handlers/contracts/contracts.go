package contracts

import (
	"encoding/json"
	"net/http"
	"strings"
	"time"

	"go.laravel.com/auth"
	"go.laravel.com/model"
	"go.laravel.com/validation"
	"go.laravel.com/validation/rule"
	"go.laravel.com/web"

	"github.com/appsyslab/ducklens/actions"
	"github.com/appsyslab/ducklens/duckengine"
	"github.com/appsyslab/ducklens/models"
	"github.com/appsyslab/ducklens/policies"
	"github.com/appsyslab/ducklens/services"
)

type GenerateContractRequest struct {
	Name    string                   `json:"name"`
	Target  duckengine.DiffTarget    `json:"target"`
	Summary duckengine.SummaryResult `json:"summary"`
}

func (f *GenerateContractRequest) Rules() validation.Rules {
	return validation.For(f,
		rule.Field(&f.Name, rule.Required, rule.Max(120)),
	)
}

type StoreContractRequest struct {
	Name       string `json:"name"`
	TargetJSON string `json:"target_json"`
	YAMLSpec   string `json:"yaml_spec"`
}

func (f *StoreContractRequest) Rules() validation.Rules {
	return validation.For(f,
		rule.Field(&f.Name, rule.Required, rule.Max(120)),
		rule.Field(&f.YAMLSpec, rule.Required),
	)
}

type UpdateContractRequest struct {
	Name       string `json:"name"`
	TargetJSON string `json:"target_json"`
	YAMLSpec   string `json:"yaml_spec"`
}

func (f *UpdateContractRequest) Rules() validation.Rules {
	return validation.For(f,
		rule.Field(&f.YAMLSpec, rule.Required),
	)
}

func Generate(r *web.Request) *web.Response {
	ws, err := model.FromRoute[models.Workspace](r, "workspace")
	if err != nil {
		return web.Fail(err)
	}
	if err := auth.Authorize(r, policies.AccessWorkspace(&ws)); err != nil {
		return web.Fail(err)
	}

	form, err := r.Validate[GenerateContractRequest]()
	if err != nil {
		return web.Fail(err)
	}
	if strings.TrimSpace(form.Target.Kind) == "" {
		return web.JSON(map[string]any{"error": "target.kind is required"}).WithStatus(http.StatusUnprocessableEntity)
	}

	spec := duckengine.GenerateContractFromSummary(form.Name, form.Target, form.Summary)
	yamlBytes, err := spec.MarshalYAML()
	if err != nil {
		return web.Fail(err)
	}

	return web.JSON(map[string]any{
		"spec": spec,
		"yaml": string(yamlBytes),
	})
}

func Store(r *web.Request) *web.Response {
	user := models.CurrentUser(r)

	ws, err := model.FromRoute[models.Workspace](r, "workspace")
	if err != nil {
		return web.Fail(err)
	}
	if err := auth.Authorize(r, policies.AccessWorkspace(&ws)); err != nil {
		return web.Fail(err)
	}

	form, err := r.Validate[StoreContractRequest]()
	if err != nil {
		return web.Fail(err)
	}

	spec, err := duckengine.ParseContractYAML([]byte(form.YAMLSpec))
	if err != nil {
		return web.JSON(map[string]any{"error": err.Error()}).WithStatus(http.StatusUnprocessableEntity)
	}

	targetJSON := strings.TrimSpace(form.TargetJSON)
	if targetJSON == "" {
		b, _ := json.Marshal(spec.Dataset.Target)
		targetJSON = string(b)
	}

	contract := models.Contract{
		UserID:      user.ID,
		WorkspaceID: ws.ID,
		Name:        strings.TrimSpace(form.Name),
		TargetJSON:  targetJSON,
		YAMLSpec:    strings.TrimSpace(form.YAMLSpec),
	}
	if err := model.Create(r, &contract); err != nil {
		return web.Fail(err)
	}

	return web.Created(contract)
}

func Update(r *web.Request) *web.Response {
	contract, err := model.FromRoute[models.Contract](r, "contract")
	if err != nil {
		return web.Fail(err)
	}
	if err := auth.Authorize(r, policies.AccessContract(&contract)); err != nil {
		return web.Fail(err)
	}

	form, err := r.Validate[UpdateContractRequest]()
	if err != nil {
		return web.Fail(err)
	}

	spec, err := duckengine.ParseContractYAML([]byte(form.YAMLSpec))
	if err != nil {
		return web.JSON(map[string]any{"error": err.Error()}).WithStatus(http.StatusUnprocessableEntity)
	}

	if strings.TrimSpace(form.Name) != "" {
		contract.Name = strings.TrimSpace(form.Name)
	}
	contract.YAMLSpec = strings.TrimSpace(form.YAMLSpec)
	if strings.TrimSpace(form.TargetJSON) != "" {
		contract.TargetJSON = strings.TrimSpace(form.TargetJSON)
	} else {
		b, _ := json.Marshal(spec.Dataset.Target)
		contract.TargetJSON = string(b)
	}

	if err := model.Save(r, &contract); err != nil {
		return web.Fail(err)
	}

	return web.JSON(contract)
}

func Destroy(r *web.Request) *web.Response {
	contract, err := model.FromRoute[models.Contract](r, "contract")
	if err != nil {
		return web.Fail(err)
	}
	if err := auth.Authorize(r, policies.DeleteContract(&contract)); err != nil {
		return web.Fail(err)
	}

	if err := model.Delete(r, &contract); err != nil {
		return web.Fail(err)
	}

	return web.JSON(map[string]any{"deleted": true})
}

func Run(r *web.Request) *web.Response {
	user := models.CurrentUser(r)

	contract, err := model.FromRoute[models.Contract](r, "contract")
	if err != nil {
		return web.Fail(err)
	}
	if err := auth.Authorize(r, policies.AccessContract(&contract)); err != nil {
		return web.Fail(err)
	}

	spec, err := duckengine.ParseContractYAML([]byte(contract.YAMLSpec))
	if err != nil {
		return web.JSON(map[string]any{"error": err.Error()}).WithStatus(http.StatusUnprocessableEntity)
	}

	sc, err := actions.LoadUserContext(r, user.ID)
	if err != nil {
		return web.Fail(err)
	}
	sc.WorkspaceID = contract.WorkspaceID

	res, runErr := services.From(r).DuckDB.RunContract(r, sc, spec)
	if runErr != nil {
		return web.JSON(map[string]any{"error": runErr.Error()}).WithStatus(http.StatusUnprocessableEntity)
	}

	status := "passed"
	if res.ErrorCount > 0 {
		status = "failed"
	} else if res.WarnCount > 0 {
		status = "warn"
	}

	resultBytes, _ := json.Marshal(res)
	now := time.Now().UTC()

	runRecord := models.ContractRun{
		ContractID:  contract.ID,
		WorkspaceID: contract.WorkspaceID,
		UserID:      user.ID,
		Status:      status,
		RowCount:    res.RowCount,
		ErrorCount:  res.ErrorCount,
		WarnCount:   res.WarnCount,
		ResultJSON:  string(resultBytes),
		DurationMs:  res.DurationMs,
		CreatedAt:   now,
	}
	if err := model.Create(r, &runRecord); err != nil {
		return web.Fail(err)
	}

	contract.LastStatus = status
	contract.LastRunAt = &now
	if err := model.Save(r, &contract); err != nil {
		return web.Fail(err)
	}

	return web.JSON(map[string]any{
		"contract": contract,
		"run":      runRecord,
		"result":   res,
	})
}

func Runs(r *web.Request) *web.Response {
	contract, err := model.FromRoute[models.Contract](r, "contract")
	if err != nil {
		return web.Fail(err)
	}
	if err := auth.Authorize(r, policies.AccessContract(&contract)); err != nil {
		return web.Fail(err)
	}

	runs, err := model.Query[models.ContractRun]().
		Where("contract_id", "=", contract.ID).
		Latest("id").
		Limit(25).
		Get(r)
	if err != nil {
		return web.Fail(err)
	}

	return web.JSON(map[string]any{
		"runs": runs,
	})
}
