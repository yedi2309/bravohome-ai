package v1

import (
	"net/http"

	"github.com/yedi2309/bravohome-ai/backend/internal/adapters/inbound/http/web"
	"github.com/yedi2309/bravohome-ai/backend/internal/application/dto"
	"github.com/yedi2309/bravohome-ai/backend/internal/domain/maintenance"
	"github.com/yedi2309/bravohome-ai/backend/internal/domain/vo"
)

// MaintenanceRequest es el cuerpo de POST /entities/{id}/maintenance y
// PUT /maintenance/{id}.
type MaintenanceRequest struct {
	Name          string      `json:"name" validate:"required,max=255"`
	Description   string      `json:"description" validate:"max=1000"`
	Date          vo.DateOnly `json:"completedDate"`
	ScheduledDate vo.DateOnly `json:"scheduledDate"`
	Cost          float64     `json:"cost" validate:"min=0"`
}

// MaintenanceResponse describe una entrada de mantenimiento.
type MaintenanceResponse struct {
	ID            vo.ID       `json:"id"`
	EntityID      vo.ID       `json:"entityId"`
	EntityName    string      `json:"entityName"`
	Name          string      `json:"name"`
	Description   string      `json:"description"`
	Date          vo.DateOnly `json:"completedDate"`
	ScheduledDate vo.DateOnly `json:"scheduledDate"`
	Cost          float64     `json:"cost"`
	Status        string      `json:"status"`
}

func maintenanceResponse(m dto.MaintenanceOut) MaintenanceResponse {
	return MaintenanceResponse{
		ID: m.ID, EntityID: m.EntityID, EntityName: m.EntityName, Name: m.Name, Description: m.Description,
		Date: m.Date, ScheduledDate: m.ScheduledDate, Cost: m.Cost, Status: string(m.Status),
	}
}

func maintenanceList(ms []dto.MaintenanceOut) []MaintenanceResponse {
	out := make([]MaintenanceResponse, len(ms))
	for i, m := range ms {
		out[i] = maintenanceResponse(m)
	}
	return out
}

func statusFilter(r *http.Request) (maintenance.StatusFilter, error) {
	return maintenance.ParseStatusFilter(r.URL.Query().Get("status"))
}

// HandleEntityMaintenanceList godoc
//
//	@Summary	Mantenimiento de una entidad
//	@Tags		Maintenance
//	@Produce	json
//	@Param		id		path		string	true	"ID de la entidad"
//	@Param		status	query		string	false	"scheduled|completed|both"
//	@Success	200		{array}		MaintenanceResponse
//	@Failure	404		{object}	web.ErrorBody
//	@Security	Bearer
//	@Router		/v1/entities/{id}/maintenance [get]
func (c *Controller) HandleEntityMaintenanceList(w http.ResponseWriter, r *http.Request) error {
	a, err := actor(r)
	if err != nil {
		return err
	}
	id, err := pathID(r, "id")
	if err != nil {
		return err
	}
	f, err := statusFilter(r)
	if err != nil {
		return err
	}
	ms, err := c.Maintenance.ListForEntity(r.Context(), a, id, f)
	if err != nil {
		return err
	}
	web.JSON(w, http.StatusOK, maintenanceList(ms))
	return nil
}

// HandleEntityMaintenanceCreate godoc
//
//	@Summary	Crear una entrada de mantenimiento
//	@Tags		Maintenance
//	@Accept		json
//	@Produce	json
//	@Param		id		path		string				true	"ID de la entidad"
//	@Param		payload	body		MaintenanceRequest	true	"Entrada"
//	@Success	201		{object}	MaintenanceResponse
//	@Failure	400		{object}	web.ErrorBody
//	@Failure	404		{object}	web.ErrorBody
//	@Security	Bearer
//	@Router		/v1/entities/{id}/maintenance [post]
func (c *Controller) HandleEntityMaintenanceCreate(w http.ResponseWriter, r *http.Request) error {
	a, err := actor(r)
	if err != nil {
		return err
	}
	id, err := pathID(r, "id")
	if err != nil {
		return err
	}
	var req MaintenanceRequest
	if err := web.Decode(r, &req); err != nil {
		return err
	}
	m, err := c.Maintenance.Save(r.Context(), a, dto.MaintenanceCmd{
		EntityID: id, Name: req.Name, Description: req.Description, Date: req.Date,
		ScheduledDate: req.ScheduledDate, Cost: req.Cost,
	})
	if err != nil {
		return err
	}
	web.JSON(w, http.StatusCreated, maintenanceResponse(m))
	return nil
}

// HandleMaintenanceList godoc
//
//	@Summary	Mantenimiento de la colección
//	@Tags		Maintenance
//	@Produce	json
//	@Param		status	query		string	false	"scheduled|completed|both"
//	@Success	200		{array}		MaintenanceResponse
//	@Security	Bearer
//	@Router		/v1/maintenance [get]
func (c *Controller) HandleMaintenanceList(w http.ResponseWriter, r *http.Request) error {
	a, err := actor(r)
	if err != nil {
		return err
	}
	f, err := statusFilter(r)
	if err != nil {
		return err
	}
	ms, err := c.Maintenance.List(r.Context(), a, f)
	if err != nil {
		return err
	}
	web.JSON(w, http.StatusOK, maintenanceList(ms))
	return nil
}

// HandleMaintenanceUpdate godoc
//
//	@Summary	Editar una entrada (marcar completada con completedDate)
//	@Tags		Maintenance
//	@Accept		json
//	@Produce	json
//	@Param		id		path		string				true	"ID de la entrada"
//	@Param		payload	body		MaintenanceRequest	true	"Entrada"
//	@Success	200		{object}	MaintenanceResponse
//	@Failure	400		{object}	web.ErrorBody
//	@Failure	404		{object}	web.ErrorBody
//	@Security	Bearer
//	@Router		/v1/maintenance/{id} [put]
func (c *Controller) HandleMaintenanceUpdate(w http.ResponseWriter, r *http.Request) error {
	a, err := actor(r)
	if err != nil {
		return err
	}
	id, err := pathID(r, "id")
	if err != nil {
		return err
	}
	var req MaintenanceRequest
	if err := web.Decode(r, &req); err != nil {
		return err
	}
	m, err := c.Maintenance.Save(r.Context(), a, dto.MaintenanceCmd{
		ID: &id, Name: req.Name, Description: req.Description, Date: req.Date,
		ScheduledDate: req.ScheduledDate, Cost: req.Cost,
	})
	if err != nil {
		return err
	}
	web.JSON(w, http.StatusOK, maintenanceResponse(m))
	return nil
}

// HandleMaintenanceDelete godoc
//
//	@Summary	Borrar una entrada de mantenimiento
//	@Tags		Maintenance
//	@Param		id	path	string	true	"ID de la entrada"
//	@Success	204
//	@Failure	404	{object}	web.ErrorBody
//	@Security	Bearer
//	@Router		/v1/maintenance/{id} [delete]
func (c *Controller) HandleMaintenanceDelete(w http.ResponseWriter, r *http.Request) error {
	a, err := actor(r)
	if err != nil {
		return err
	}
	id, err := pathID(r, "id")
	if err != nil {
		return err
	}
	if err := c.Maintenance.Delete(r.Context(), a, id); err != nil {
		return err
	}
	web.NoContent(w)
	return nil
}
