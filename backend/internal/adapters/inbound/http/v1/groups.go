package v1

import (
	"net/http"
	"time"

	"github.com/go-chi/chi/v5"

	"github.com/yedi2309/bravohome-ai/backend/internal/adapters/inbound/http/web"
	"github.com/yedi2309/bravohome-ai/backend/internal/application/dto"
	"github.com/yedi2309/bravohome-ai/backend/internal/domain"
	"github.com/yedi2309/bravohome-ai/backend/internal/domain/vo"
)

// GroupRequest es el cuerpo de POST y PUT /groups.
type GroupRequest struct {
	Name     string `json:"name" validate:"required,max=255"`
	Currency string `json:"currency" validate:"omitempty,len=3,alpha"`
}

// GroupResponse describe una colección.
type GroupResponse struct {
	ID        vo.ID     `json:"id"`
	Name      string    `json:"name"`
	Currency  string    `json:"currency"`
	Role      string    `json:"role"`
	CreatedAt time.Time `json:"createdAt"`
}

// MemberResponse describe a un miembro.
type MemberResponse struct {
	UserID vo.ID  `json:"userId"`
	Name   string `json:"name"`
	Email  string `json:"email"`
	Role   string `json:"role"`
}

// InvitationRequest es el cuerpo de POST /groups/invitations.
type InvitationRequest struct {
	Uses      int       `json:"uses" validate:"min=1,max=100"`
	ExpiresAt time.Time `json:"expiresAt"`
}

// InvitationResponse describe una invitación sin token.
type InvitationResponse struct {
	ID        vo.ID     `json:"id"`
	ExpiresAt time.Time `json:"expiresAt"`
	Uses      int       `json:"uses"`
}

// InvitationCreatedResponse incluye el token una única vez.
type InvitationCreatedResponse struct {
	InvitationResponse
	Token string `json:"token"`
}

// GroupStatisticsResponse son los totales de la colección.
type GroupStatisticsResponse struct {
	TotalUsers        int     `json:"totalUsers"`
	TotalItems        int     `json:"totalItems"`
	TotalLocations    int     `json:"totalLocations"`
	TotalTags         int     `json:"totalTags"`
	TotalItemPrice    float64 `json:"totalItemPrice"`
	TotalWithWarranty int     `json:"totalWithWarranty"`
}

// ValuePointResponse es un punto de la serie de valor.
type ValuePointResponse struct {
	Date  vo.DateOnly `json:"date"`
	Value float64     `json:"value"`
	Name  string      `json:"name"`
}

// ValueOverTimeResponse es la serie de valor de compra acumulado.
type ValueOverTimeResponse struct {
	Start   vo.DateOnly          `json:"start"`
	End     vo.DateOnly          `json:"end"`
	Entries []ValuePointResponse `json:"entries"`
}

// OrganizerTotalResponse es un total por ubicación o etiqueta.
type OrganizerTotalResponse struct {
	ID    vo.ID   `json:"id"`
	Name  string  `json:"name"`
	Total float64 `json:"total"`
	// Count es el número de artículos que suman Total.
	Count int `json:"count"`
}

func groupResponse(g dto.GroupOut) GroupResponse {
	return GroupResponse{ID: g.ID, Name: g.Name, Currency: g.Currency, Role: g.Role.String(), CreatedAt: g.CreatedAt}
}

// HandleGroupsAll godoc
//
//	@Summary	Colecciones del usuario
//	@Tags		Group
//	@Produce	json
//	@Success	200	{array}	GroupResponse
//	@Security	Bearer
//	@Router		/v1/groups/all [get]
func (c *Controller) HandleGroupsAll(w http.ResponseWriter, r *http.Request) error {
	a, err := actor(r)
	if err != nil {
		return err
	}
	gs, err := c.Groups.ListMine(r.Context(), a)
	if err != nil {
		return err
	}
	out := make([]GroupResponse, len(gs))
	for i, g := range gs {
		out[i] = groupResponse(g)
	}
	web.JSON(w, http.StatusOK, out)
	return nil
}

// HandleGroupCreate godoc
//
//	@Summary	Crear una colección
//	@Tags		Group
//	@Accept		json
//	@Produce	json
//	@Param		payload	body		GroupRequest	true	"Colección"
//	@Success	201		{object}	GroupResponse
//	@Failure	400		{object}	web.ErrorBody
//	@Security	Bearer
//	@Router		/v1/groups [post]
func (c *Controller) HandleGroupCreate(w http.ResponseWriter, r *http.Request) error {
	a, err := actor(r)
	if err != nil {
		return err
	}
	var req GroupRequest
	if err := web.Decode(r, &req); err != nil {
		return err
	}
	g, err := c.Groups.Create(r.Context(), a, dto.GroupUpsertCmd{Name: req.Name, Currency: req.Currency})
	if err != nil {
		return err
	}
	web.JSON(w, http.StatusCreated, groupResponse(g))
	return nil
}

// HandleGroupGet godoc
//
//	@Summary	Colección activa
//	@Tags		Group
//	@Produce	json
//	@Success	200	{object}	GroupResponse
//	@Security	Bearer
//	@Router		/v1/groups [get]
func (c *Controller) HandleGroupGet(w http.ResponseWriter, r *http.Request) error {
	a, err := actor(r)
	if err != nil {
		return err
	}
	g, err := c.Groups.Get(r.Context(), a)
	if err != nil {
		return err
	}
	web.JSON(w, http.StatusOK, groupResponse(g))
	return nil
}

// HandleGroupUpdate godoc
//
//	@Summary	Editar nombre y moneda (propietarios)
//	@Tags		Group
//	@Accept		json
//	@Produce	json
//	@Param		payload	body		GroupRequest	true	"Colección"
//	@Success	200		{object}	GroupResponse
//	@Failure	403		{object}	web.ErrorBody
//	@Security	Bearer
//	@Router		/v1/groups [put]
func (c *Controller) HandleGroupUpdate(w http.ResponseWriter, r *http.Request) error {
	a, err := actor(r)
	if err != nil {
		return err
	}
	var req GroupRequest
	if err := web.Decode(r, &req); err != nil {
		return err
	}
	g, err := c.Groups.Update(r.Context(), a, dto.GroupUpsertCmd{Name: req.Name, Currency: req.Currency})
	if err != nil {
		return err
	}
	web.JSON(w, http.StatusOK, groupResponse(g))
	return nil
}

// HandleGroupDelete godoc
//
//	@Summary	Borrar la colección activa (propietarios)
//	@Tags		Group
//	@Success	204
//	@Failure	400	{object}	web.ErrorBody	"Es la última colección del usuario"
//	@Failure	403	{object}	web.ErrorBody
//	@Security	Bearer
//	@Router		/v1/groups [delete]
func (c *Controller) HandleGroupDelete(w http.ResponseWriter, r *http.Request) error {
	a, err := actor(r)
	if err != nil {
		return err
	}
	if err := c.Groups.Delete(r.Context(), a); err != nil {
		return err
	}
	web.NoContent(w)
	return nil
}

// HandleGroupMembers godoc
//
//	@Summary	Miembros de la colección
//	@Tags		Group
//	@Produce	json
//	@Success	200	{array}	MemberResponse
//	@Security	Bearer
//	@Router		/v1/groups/members [get]
func (c *Controller) HandleGroupMembers(w http.ResponseWriter, r *http.Request) error {
	a, err := actor(r)
	if err != nil {
		return err
	}
	ms, err := c.Groups.Members(r.Context(), a)
	if err != nil {
		return err
	}
	out := make([]MemberResponse, len(ms))
	for i, m := range ms {
		out[i] = MemberResponse{UserID: m.UserID, Name: m.Name, Email: m.Email, Role: m.Role.String()}
	}
	web.JSON(w, http.StatusOK, out)
	return nil
}

// HandleGroupMemberRemove godoc
//
//	@Summary	Expulsar a un miembro (propietarios)
//	@Tags		Group
//	@Param		user_id	path	string	true	"ID del usuario"
//	@Success	204
//	@Failure	400	{object}	web.ErrorBody	"Último propietario"
//	@Failure	404	{object}	web.ErrorBody
//	@Security	Bearer
//	@Router		/v1/groups/members/{user_id} [delete]
func (c *Controller) HandleGroupMemberRemove(w http.ResponseWriter, r *http.Request) error {
	a, err := actor(r)
	if err != nil {
		return err
	}
	id, err := pathID(r, "user_id")
	if err != nil {
		return err
	}
	if err := c.Groups.RemoveMember(r.Context(), a, id); err != nil {
		return err
	}
	web.NoContent(w)
	return nil
}

// HandleInvitationsList godoc
//
//	@Summary	Invitaciones vigentes
//	@Tags		Group
//	@Produce	json
//	@Success	200	{array}	InvitationResponse
//	@Security	Bearer
//	@Router		/v1/groups/invitations [get]
func (c *Controller) HandleInvitationsList(w http.ResponseWriter, r *http.Request) error {
	a, err := actor(r)
	if err != nil {
		return err
	}
	invs, err := c.Groups.Invitations(r.Context(), a)
	if err != nil {
		return err
	}
	out := make([]InvitationResponse, len(invs))
	for i, inv := range invs {
		out[i] = InvitationResponse{ID: inv.ID, ExpiresAt: inv.ExpiresAt, Uses: inv.Uses}
	}
	web.JSON(w, http.StatusOK, out)
	return nil
}

// HandleInvitationCreate godoc
//
//	@Summary	Crear una invitación (propietarios)
//	@Tags		Group
//	@Accept		json
//	@Produce	json
//	@Param		payload	body		InvitationRequest	true	"Usos (1..100) y caducidad"
//	@Success	201		{object}	InvitationCreatedResponse
//	@Failure	400		{object}	web.ErrorBody
//	@Failure	403		{object}	web.ErrorBody
//	@Security	Bearer
//	@Router		/v1/groups/invitations [post]
func (c *Controller) HandleInvitationCreate(w http.ResponseWriter, r *http.Request) error {
	a, err := actor(r)
	if err != nil {
		return err
	}
	var req InvitationRequest
	if err := web.Decode(r, &req); err != nil {
		return err
	}
	inv, err := c.Groups.CreateInvitation(r.Context(), a, dto.CreateInvitationCmd{Uses: req.Uses, ExpiresAt: req.ExpiresAt})
	if err != nil {
		return err
	}
	w.Header().Set("Cache-Control", "no-store")
	web.JSON(w, http.StatusCreated, InvitationCreatedResponse{
		InvitationResponse: InvitationResponse{ID: inv.ID, ExpiresAt: inv.ExpiresAt, Uses: inv.Uses}, Token: inv.Token,
	})
	return nil
}

// HandleInvitationDelete godoc
//
//	@Summary	Revocar una invitación (propietarios)
//	@Tags		Group
//	@Param		id	path	string	true	"ID de la invitación"
//	@Success	204
//	@Failure	404	{object}	web.ErrorBody
//	@Security	Bearer
//	@Router		/v1/groups/invitations/{id} [delete]
func (c *Controller) HandleInvitationDelete(w http.ResponseWriter, r *http.Request) error {
	a, err := actor(r)
	if err != nil {
		return err
	}
	id, err := pathID(r, "id")
	if err != nil {
		return err
	}
	if err := c.Groups.DeleteInvitation(r.Context(), a, id); err != nil {
		return err
	}
	web.NoContent(w)
	return nil
}

// HandleInvitationAccept godoc
//
//	@Summary	Aceptar una invitación
//	@Tags		Group
//	@Produce	json
//	@Param		token	path		string	true	"Token de invitación"
//	@Success	200		{object}	GroupResponse
//	@Failure	404		{object}	web.ErrorBody	"Token inválido, caducado o agotado"
//	@Failure	409		{object}	web.ErrorBody	"Ya es miembro"
//	@Security	Bearer
//	@Router		/v1/groups/invitations/{token} [post]
func (c *Controller) HandleInvitationAccept(w http.ResponseWriter, r *http.Request) error {
	a, err := actor(r)
	if err != nil {
		return err
	}
	if err := a.RequireUserToken(); err != nil {
		return err
	}
	g, err := c.Groups.AcceptInvitation(r.Context(), a.UserID, chi.URLParam(r, "token"))
	if err != nil {
		return err
	}
	web.JSON(w, http.StatusOK, groupResponse(g))
	return nil
}

// HandleGroupStatistics godoc
//
//	@Summary	Totales de la colección
//	@Tags		Statistics
//	@Produce	json
//	@Success	200	{object}	GroupStatisticsResponse
//	@Security	Bearer
//	@Router		/v1/groups/statistics [get]
func (c *Controller) HandleGroupStatistics(w http.ResponseWriter, r *http.Request) error {
	a, err := actor(r)
	if err != nil {
		return err
	}
	s, err := c.Groups.Statistics(r.Context(), a)
	if err != nil {
		return err
	}
	web.JSON(w, http.StatusOK, GroupStatisticsResponse(s))
	return nil
}

// HandleStatisticsPurchasePrice godoc
//
//	@Summary	Valor de compra acumulado
//	@Tags		Statistics
//	@Produce	json
//	@Param		start	query		string	false	"YYYY-MM-DD (por defecto, un año antes de end)"
//	@Param		end		query		string	false	"YYYY-MM-DD (por defecto, hoy)"
//	@Success	200		{object}	ValueOverTimeResponse
//	@Failure	400		{object}	web.ErrorBody
//	@Security	Bearer
//	@Router		/v1/groups/statistics/purchase-price [get]
func (c *Controller) HandleStatisticsPurchasePrice(w http.ResponseWriter, r *http.Request) error {
	a, err := actor(r)
	if err != nil {
		return err
	}
	var v domain.Validator
	q := r.URL.Query()
	start, end := queryDate(q, "start", &v), queryDate(q, "end", &v)
	if err := v.Err(); err != nil {
		return err
	}
	s, err := c.Groups.PurchasePriceOverTime(r.Context(), a, start, end)
	if err != nil {
		return err
	}
	pts := make([]ValuePointResponse, len(s.Points))
	for i, p := range s.Points {
		pts[i] = ValuePointResponse{Date: p.Date, Value: p.Value, Name: p.Name}
	}
	web.JSON(w, http.StatusOK, ValueOverTimeResponse{Start: s.Start, End: s.End, Entries: pts})
	return nil
}

func totalsResponse(ts []dto.OrganizerTotal) []OrganizerTotalResponse {
	out := make([]OrganizerTotalResponse, len(ts))
	for i, t := range ts {
		out[i] = OrganizerTotalResponse(t)
	}
	return out
}

// HandleStatisticsLocations godoc
//
//	@Summary	Valor por ubicación
//	@Tags		Statistics
//	@Produce	json
//	@Success	200	{array}	OrganizerTotalResponse
//	@Security	Bearer
//	@Router		/v1/groups/statistics/locations [get]
func (c *Controller) HandleStatisticsLocations(w http.ResponseWriter, r *http.Request) error {
	a, err := actor(r)
	if err != nil {
		return err
	}
	ts, err := c.Groups.TotalsByLocation(r.Context(), a)
	if err != nil {
		return err
	}
	web.JSON(w, http.StatusOK, totalsResponse(ts))
	return nil
}

// HandleStatisticsTags godoc
//
//	@Summary	Valor por etiqueta
//	@Tags		Statistics
//	@Produce	json
//	@Success	200	{array}	OrganizerTotalResponse
//	@Security	Bearer
//	@Router		/v1/groups/statistics/tags [get]
func (c *Controller) HandleStatisticsTags(w http.ResponseWriter, r *http.Request) error {
	a, err := actor(r)
	if err != nil {
		return err
	}
	ts, err := c.Groups.TotalsByTag(r.Context(), a)
	if err != nil {
		return err
	}
	web.JSON(w, http.StatusOK, totalsResponse(ts))
	return nil
}
