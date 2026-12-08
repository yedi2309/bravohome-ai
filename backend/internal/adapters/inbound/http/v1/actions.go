package v1

import (
	"context"
	"net/http"

	"github.com/yedi2309/bravohome-ai/backend/internal/adapters/inbound/http/web"
	"github.com/yedi2309/bravohome-ai/backend/internal/application/dto"
	"github.com/yedi2309/bravohome-ai/backend/internal/domain/vo"
)

// ActionResultResponse es la respuesta de las acciones de mantenimiento.
type ActionResultResponse struct {
	Completed int `json:"completed"`
}

// WipeInventoryRequest son las opciones de wipe-inventory.
type WipeInventoryRequest struct {
	WipeTags        bool `json:"wipeTags"`
	WipeLocations   bool `json:"wipeLocations"`
	WipeMaintenance bool `json:"wipeMaintenance"`
}

// action adapta una acción sin cuerpo.
func (c *Controller) action(w http.ResponseWriter, r *http.Request, fn func(context.Context, dto.Actor) (dto.ActionResult, error)) error {
	a, err := actor(r)
	if err != nil {
		return err
	}
	res, err := fn(r.Context(), a)
	if err != nil {
		return err
	}
	web.JSON(w, http.StatusOK, ActionResultResponse{Completed: res.Completed})
	return nil
}

// HandleActionEnsureAssetIDs godoc
//
//	@Summary	Asignar Asset ID a las entidades que no lo tienen
//	@Tags		Actions
//	@Produce	json
//	@Success	200	{object}	ActionResultResponse
//	@Security	Bearer
//	@Router		/v1/actions/ensure-asset-ids [post]
func (c *Controller) HandleActionEnsureAssetIDs(w http.ResponseWriter, r *http.Request) error {
	return c.action(w, r, c.Actions.EnsureAssetIDs)
}

// HandleActionZeroTimeFields godoc
//
//	@Summary	Normalizar las fechas a medianoche UTC
//	@Tags		Actions
//	@Produce	json
//	@Success	200	{object}	ActionResultResponse
//	@Security	Bearer
//	@Router		/v1/actions/zero-item-time-fields [post]
func (c *Controller) HandleActionZeroTimeFields(w http.ResponseWriter, r *http.Request) error {
	return c.action(w, r, c.Actions.ZeroItemTimeFields)
}

// HandleActionEnsureImportRefs godoc
//
//	@Summary	Asignar import_ref a las entidades que no lo tienen
//	@Tags		Actions
//	@Produce	json
//	@Success	200	{object}	ActionResultResponse
//	@Security	Bearer
//	@Router		/v1/actions/ensure-import-refs [post]
func (c *Controller) HandleActionEnsureImportRefs(w http.ResponseWriter, r *http.Request) error {
	return c.action(w, r, c.Actions.EnsureImportRefs)
}

// HandleActionSetPrimaryPhotos godoc
//
//	@Summary	Marcar la primera foto como principal donde falte
//	@Tags		Actions
//	@Produce	json
//	@Success	200	{object}	ActionResultResponse
//	@Security	Bearer
//	@Router		/v1/actions/set-primary-photos [post]
func (c *Controller) HandleActionSetPrimaryPhotos(w http.ResponseWriter, r *http.Request) error {
	return c.action(w, r, c.Actions.SetPrimaryPhotos)
}

// HandleActionCreateMissingThumbnails godoc
//
//	@Summary	Encolar las miniaturas que falten
//	@Tags		Actions
//	@Produce	json
//	@Success	200	{object}	ActionResultResponse
//	@Failure	503	{object}	web.ErrorBody
//	@Security	Bearer
//	@Router		/v1/actions/create-missing-thumbnails [post]
func (c *Controller) HandleActionCreateMissingThumbnails(w http.ResponseWriter, r *http.Request) error {
	return c.action(w, r, c.Actions.CreateMissingThumbnails)
}

// HandleActionWipeInventory godoc
//
//	@Summary		Borrar todo el inventario
//	@Description	Solo el propietario; bloqueado en modo demo. Auditado como inventory.wiped.
//	@Tags			Actions
//	@Accept			json
//	@Produce		json
//	@Param			payload	body		WipeInventoryRequest	false	"Opciones"
//	@Success		200		{object}	ActionResultResponse
//	@Failure		403		{object}	web.ErrorBody
//	@Security		Bearer
//	@Router			/v1/actions/wipe-inventory [post]
func (c *Controller) HandleActionWipeInventory(w http.ResponseWriter, r *http.Request) error {
	a, err := actor(r)
	if err != nil {
		return err
	}
	var req WipeInventoryRequest
	if r.ContentLength != 0 {
		if err := web.Decode(r, &req); err != nil {
			return err
		}
	}
	res, err := c.Actions.WipeInventory(r.Context(), a, dto.WipeOptions{
		WipeTags: req.WipeTags, WipeLocations: req.WipeLocations, WipeMaintenance: req.WipeMaintenance,
	})
	if err != nil {
		return err
	}
	web.JSON(w, http.StatusOK, ActionResultResponse{Completed: res.Completed})
	return nil
}

// --- Notifiers ------------------------------------------------------------------------

// NotifierRequest crea o actualiza un notifier.
type NotifierRequest struct {
	Name     string `json:"name" validate:"required,max=255"`
	URL      string `json:"url" validate:"required,max=2083"`
	IsActive *bool  `json:"isActive"`
}

// NotifierUpdateRequest actualiza un notifier; la URL vacía conserva la actual.
type NotifierUpdateRequest struct {
	Name     string `json:"name" validate:"required,max=255"`
	URL      string `json:"url" validate:"max=2083"`
	IsActive bool   `json:"isActive"`
}

// NotifierTestRequest es el cuerpo de POST /notifiers/test.
type NotifierTestRequest struct {
	URL string `json:"url" validate:"required,max=2083"`
}

// NotifierResponse describe un notifier sin credenciales.
type NotifierResponse struct {
	ID       vo.ID  `json:"id"`
	Name     string `json:"name"`
	URL      string `json:"url"`
	IsActive bool   `json:"isActive"`
}

func notifierResponse(n dto.NotifierOut) NotifierResponse {
	return NotifierResponse{ID: n.ID, Name: n.Name, URL: n.RedactedURL, IsActive: n.IsActive}
}

// HandleNotifiersList godoc
//
//	@Summary	Notifiers del usuario en la colección
//	@Tags		Notifiers
//	@Produce	json
//	@Success	200	{array}	NotifierResponse
//	@Security	Bearer
//	@Router		/v1/notifiers [get]
func (c *Controller) HandleNotifiersList(w http.ResponseWriter, r *http.Request) error {
	a, err := actor(r)
	if err != nil {
		return err
	}
	ns, err := c.Maintenance.Notifiers(r.Context(), a)
	if err != nil {
		return err
	}
	res := make([]NotifierResponse, len(ns))
	for i, n := range ns {
		res[i] = notifierResponse(n)
	}
	web.JSON(w, http.StatusOK, res)
	return nil
}

// HandleNotifierCreate godoc
//
//	@Summary	Crear un notifier Shoutrrr
//	@Tags		Notifiers
//	@Accept		json
//	@Produce	json
//	@Param		payload	body		NotifierRequest	true	"Notifier"
//	@Success	201		{object}	NotifierResponse
//	@Failure	400		{object}	web.ErrorBody
//	@Security	Bearer
//	@Router		/v1/notifiers [post]
func (c *Controller) HandleNotifierCreate(w http.ResponseWriter, r *http.Request) error {
	a, err := actor(r)
	if err != nil {
		return err
	}
	var req NotifierRequest
	if err := web.Decode(r, &req); err != nil {
		return err
	}
	active := req.IsActive == nil || *req.IsActive
	n, err := c.Maintenance.SaveNotifier(r.Context(), a, dto.NotifierCmd{Name: req.Name, URL: req.URL, IsActive: active})
	if err != nil {
		return err
	}
	web.JSON(w, http.StatusCreated, notifierResponse(n))
	return nil
}

// HandleNotifierUpdate godoc
//
//	@Summary	Actualizar un notifier
//	@Tags		Notifiers
//	@Accept		json
//	@Produce	json
//	@Param		id		path		string					true	"ID del notifier"
//	@Param		payload	body		NotifierUpdateRequest	true	"Notifier"
//	@Success	200		{object}	NotifierResponse
//	@Failure	400		{object}	web.ErrorBody
//	@Failure	404		{object}	web.ErrorBody
//	@Security	Bearer
//	@Router		/v1/notifiers/{id} [put]
func (c *Controller) HandleNotifierUpdate(w http.ResponseWriter, r *http.Request) error {
	a, err := actor(r)
	if err != nil {
		return err
	}
	id, err := pathID(r, "id")
	if err != nil {
		return err
	}
	var req NotifierUpdateRequest
	if err := web.Decode(r, &req); err != nil {
		return err
	}
	n, err := c.Maintenance.SaveNotifier(r.Context(), a, dto.NotifierCmd{ID: &id, Name: req.Name, URL: req.URL, IsActive: req.IsActive})
	if err != nil {
		return err
	}
	web.JSON(w, http.StatusOK, notifierResponse(n))
	return nil
}

// HandleNotifierDelete godoc
//
//	@Summary	Borrar un notifier
//	@Tags		Notifiers
//	@Param		id	path	string	true	"ID del notifier"
//	@Success	204
//	@Failure	404	{object}	web.ErrorBody
//	@Security	Bearer
//	@Router		/v1/notifiers/{id} [delete]
func (c *Controller) HandleNotifierDelete(w http.ResponseWriter, r *http.Request) error {
	a, err := actor(r)
	if err != nil {
		return err
	}
	id, err := pathID(r, "id")
	if err != nil {
		return err
	}
	if err := c.Maintenance.DeleteNotifier(r.Context(), a, id); err != nil {
		return err
	}
	web.NoContent(w)
	return nil
}

// HandleNotifierTest godoc
//
//	@Summary		Enviar un mensaje de prueba
//	@Description	Envía "Test message from BravoHome". Limitado a 10 peticiones por minuto e IP; los destinos internos se bloquean (SSRF).
//	@Tags			Notifiers
//	@Accept			json
//	@Param			payload	body	NotifierTestRequest	true	"URL Shoutrrr"
//	@Success		204
//	@Failure		400	{object}	web.ErrorBody
//	@Failure		429	{object}	web.ErrorBody
//	@Failure		502	{object}	web.ErrorBody
//	@Security		Bearer
//	@Router			/v1/notifiers/test [post]
func (c *Controller) HandleNotifierTest(w http.ResponseWriter, r *http.Request) error {
	a, err := actor(r)
	if err != nil {
		return err
	}
	var req NotifierTestRequest
	if err := web.Decode(r, &req); err != nil {
		return err
	}
	if err := c.Maintenance.TestNotifier(r.Context(), a, req.URL); err != nil {
		return err
	}
	web.NoContent(w)
	return nil
}
