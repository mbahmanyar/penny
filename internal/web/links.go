package web

import (
	"bytes"
	"errors"
	"net/http"
	"net/url"
	"strconv"
	"strings"

	"github.com/gin-gonic/gin"

	"penny/internal/destination"
	"penny/internal/links"
	"penny/internal/qrcode"
	"penny/internal/users"
)

// linkDone are the messages that can follow a change.
var linkDone = map[string]string{
	"created":  "The link is ready to share.",
	"saved":    "The changes are saved.",
	"disabled": "The link is disabled. Visitors see that it is no longer available.",
	"enabled":  "The link works again.",
	"deleted":  "The link is deleted.",
}

type linkListData struct {
	links.Page
	Actor  users.User // who is looking
	Owner  string     // the value of the owner parameter
	Owners []users.User
	Tags   []string
	Done   string
	Back   string // this view, to return to after a change
}

// MayChange reports whether a row offers Edit.
func (d linkListData) MayChange(l links.Link) bool { return l.MayChange(d.Actor) }

// MayEnable reports whether a switched-off row offers Enable.
func (d linkListData) MayEnable(l links.Link) bool { return l.MayEnable(d.Actor) }

// MayHold reports whether a row's Disable holds the link, and so whether a
// switched-off row also offers to keep it off.
func (d linkListData) MayHold(l links.Link) bool { return l.MayHold(d.Actor) }

// Filtered reports whether something narrows the list down.
func (d linkListData) Filtered() bool {
	return d.Filter.Search != "" || d.Filter.Tag != "" || d.Filter.Status != ""
}

// PageURL is this view on another page.
func (d linkListData) PageURL(offset int) string { return listURL(d.Filter, d.Filter.Page+offset) }

// TagURL is everything with a tag, for the same owner. An empty tag means all.
func (d linkListData) TagURL(tag string) string {
	return listURL(links.Filter{Tag: tag, Everyone: d.Filter.Everyone, OwnerID: d.Filter.OwnerID}, 1)
}

func listURL(f links.Filter, page int) string {
	values := url.Values{}
	set := func(name, value string) {
		if value != "" {
			values.Set(name, value)
		}
	}
	set("q", f.Search)
	set("tag", f.Tag)
	set("status", f.Status)
	set("sort", f.Sort)
	set("owner", ownerParam(f))
	if page > 1 {
		set("page", strconv.Itoa(page))
	}
	if len(values) == 0 {
		return "/app"
	}
	return "/app?" + values.Encode()
}

// askedOwner is a filter with whose links the address asks for.
func askedOwner(c *gin.Context) (f links.Filter) {
	if owner := c.Query("owner"); owner == "all" {
		f.Everyone = true
	} else {
		f.OwnerID, _ = strconv.ParseInt(owner, 10, 64)
	}
	return f
}

// ownerParam is the owner parameter that asks for the same links again.
func ownerParam(f links.Filter) string {
	switch {
	case f.Everyone:
		return "all"
	case f.OwnerID != 0:
		return strconv.FormatInt(f.OwnerID, 10)
	}
	return ""
}

func (s *Server) listLinks(c *gin.Context) {
	actor, _ := currentUser(c)
	f := askedOwner(c)
	f.Search, f.Tag, f.Status, f.Sort = c.Query("q"), c.Query("tag"), c.Query("status"), c.Query("sort")
	f.Page, _ = strconv.Atoi(c.Query("page"))

	page, err := s.links.List(c.Request.Context(), actor, f)
	if err != nil {
		s.fail(c, err)
		return
	}
	data := linkListData{
		Page: page, Actor: actor, Owner: ownerParam(page.Filter), Done: linkDone[c.Query("done")],
		Back: listURL(page.Filter, page.Filter.Page),
	}
	if data.Tags, data.Owners, err = s.filterChoices(c, page.Filter); err != nil {
		s.fail(c, err)
		return
	}
	s.render(c, http.StatusOK, "links.html", view{Title: "Links", Data: data})
}

// filterChoices returns what tag-field and owner-field offer: the tags of the
// chosen owner, and everyone for an admin.
func (s *Server) filterChoices(c *gin.Context, f links.Filter) (tags []string, owners []users.User, err error) {
	actor, _ := currentUser(c)
	if tags, err = s.links.Tags(c.Request.Context(), actor, f); err != nil || !actor.IsAdmin() {
		return tags, nil, err
	}
	owners, err = s.users.ListUsers(c.Request.Context(), actor)
	return tags, owners, err
}

type linkFormData struct {
	form
	Link    links.Link // zero when creating; only ever the person's own
	Tags    []string   // suggestions
	Preview preview
	Done    string
	// PasswordTyped says that a password was typed in a form that came back
	// with problems. It is never sent back, so it must be entered again.
	PasswordTyped bool
}

// PasswordField is the link password input. It is a text field, so that the
// owner sees what they will pass on, and it is never filled in.
func (d linkFormData) PasswordField() field {
	hint := "Visitors must enter it before they arrive. Leave it empty for no password."
	switch {
	case d.PasswordTyped:
		hint = "Enter the new password again."
	case d.Link.HasPassword:
		hint = "A password is set. It is never shown. Leave this empty to keep it."
	}
	out := d.Optional("password", "Password (optional)", hint+" Short passwords can be guessed, longer ones are safer.")
	out.Value = ""
	return out
}

// fallbackAlone explains a fallback address that is saved without an expiry.
const fallbackAlone = "This has no effect until an expiry is set."

// FallbackHint explains the fallback field, and warns when it has no effect.
func (d linkFormData) FallbackHint() string {
	if strings.TrimSpace(d.Values.Get("fallback_url")) != "" && strings.TrimSpace(d.Values.Get("expires_at")) == "" {
		return fallbackAlone
	}
	return "Where visitors go once the link has expired, for example a page with current offers."
}

// preview is where visitors would be sent, or a hint.
type preview struct{ Address, Hint string }

func linkInput(values url.Values) links.Input {
	return links.Input{
		Destination: values.Get("destination"), Slug: values.Get("slug"), Title: values.Get("title"), Tags: values.Get("tags"),
		UTM: destination.UTM{
			Source: values.Get("utm_source"), Medium: values.Get("utm_medium"), Campaign: values.Get("utm_campaign"),
			Term: values.Get("utm_term"), Content: values.Get("utm_content"),
		},
		Expires: values.Get("expires_at"), Fallback: values.Get("fallback_url"),
		Password: values.Get("password"), RemovePassword: values.Get("remove_password") == "1",
	}
}

// renderLinkForm shows the form for a new link, or for an existing one.
func (s *Server) renderLinkForm(c *gin.Context, status int, link links.Link, f form) {
	actor, _ := currentUser(c)
	data := linkFormData{
		form: f, Link: link,
		Preview: s.preview(f.Values), Done: linkDone[c.Query("done")],
		PasswordTyped: f.Values.Get("password") != "",
	}
	var err error
	if data.Tags, err = s.links.Tags(c.Request.Context(), actor, links.Filter{}); err != nil {
		s.fail(c, err)
		return
	}
	title := "Create link"
	if link.ID != 0 {
		title = "Edit link"
	}
	s.render(c, status, "link_form.html", view{Title: title, Data: data})
}

func (s *Server) newLinkForm(c *gin.Context) {
	s.renderLinkForm(c, http.StatusOK, links.Link{}, form{Values: url.Values{}})
}

func (s *Server) createLink(c *gin.Context) {
	actor, _ := currentUser(c)
	link, err := s.links.Create(c.Request.Context(), actor, linkInput(c.Request.PostForm))
	var problems users.FieldErrors
	switch {
	case errors.As(err, &problems):
		s.renderLinkForm(c, http.StatusUnprocessableEntity, links.Link{}, form{Values: c.Request.PostForm, Problems: problems})
	case err != nil:
		s.refused(c, err)
	default:
		c.Redirect(http.StatusSeeOther, linkPath(link.ID)+"?done=created")
	}
}

func (s *Server) preview(values url.Values) preview {
	if strings.TrimSpace(values.Get("destination")) == "" {
		return preview{Hint: "Enter a destination to see where visitors will arrive."}
	}
	address, problems := s.links.Preview(linkInput(values))
	if len(problems) > 0 {
		return preview{Hint: "The final address appears here once the destination and UTM fields are valid."}
	}
	return preview{Address: address}
}

// previewLink answers htmx while someone fills in the form.
func (s *Server) previewLink(c *gin.Context) {
	var part bytes.Buffer
	if err := s.pages["link_form.html"].ExecuteTemplate(&part, "preview", s.preview(c.Request.PostForm)); err != nil {
		s.fail(c, err)
		return
	}
	c.Data(http.StatusOK, "text/html; charset=utf-8", part.Bytes())
}

func (s *Server) editLinkForm(c *gin.Context) {
	link, ok := s.pathLink(c)
	if !ok {
		return
	}
	if actor, _ := currentUser(c); !link.MayChange(actor) {
		s.linkRefused(c, link, links.ErrOwnerOnly)
		return
	}
	values := url.Values{
		"destination": {link.Destination}, "title": {link.Title}, "tags": {strings.Join(link.Tags, ", ")},
		"expires_at": {links.ExpiryText(link.ExpiresAt, s.zone)}, "fallback_url": {link.FallbackURL},
	}
	for _, p := range link.UTM.Params() {
		values.Set(p.Name, p.Value)
	}
	s.renderLinkForm(c, http.StatusOK, link, form{Values: values})
}

func (s *Server) editLink(c *gin.Context) {
	link, ok := s.pathLink(c)
	if !ok {
		return
	}
	actor, _ := currentUser(c)
	err := s.links.Edit(c.Request.Context(), actor, link.ID, linkInput(c.Request.PostForm))
	var problems users.FieldErrors
	switch {
	case errors.As(err, &problems):
		s.renderLinkForm(c, http.StatusUnprocessableEntity, link, form{Values: c.Request.PostForm, Problems: problems})
	case err != nil:
		s.linkRefused(c, link, err)
	default:
		c.Redirect(http.StatusSeeOther, linkPath(link.ID)+"?done=saved")
	}
}

func (s *Server) disableLink(c *gin.Context) {
	link, ok := s.pathLink(c)
	if !ok {
		return
	}
	actor, _ := currentUser(c)
	err := s.links.Disable(c.Request.Context(), actor, link.ID, c.Request.PostForm.Get("reason"))
	if problems := (users.FieldErrors{}); errors.As(err, &problems) {
		s.renderLinkPage(c, http.StatusUnprocessableEntity, link, form{Values: c.Request.PostForm, Problems: problems})
		return
	}
	s.finishLink(c, link, err, "disabled")
}

func (s *Server) enableLink(c *gin.Context) {
	if link, ok := s.pathLink(c); ok {
		actor, _ := currentUser(c)
		s.finishLink(c, link, s.links.Enable(c.Request.Context(), actor, link.ID), "enabled")
	}
}

func (s *Server) deleteLinkForm(c *gin.Context) {
	link, ok := s.pathLink(c)
	if !ok {
		return
	}
	if actor, _ := currentUser(c); !link.MayChange(actor) {
		s.linkRefused(c, link, links.ErrOwnerOnly)
		return
	}
	s.render(c, http.StatusOK, "link_delete.html", view{Title: "Delete link", Narrow: true, Data: link})
}

func (s *Server) deleteLink(c *gin.Context) {
	if link, ok := s.pathLink(c); ok {
		actor, _ := currentUser(c)
		s.finishLink(c, link, s.links.Delete(c.Request.Context(), actor, link.ID), "deleted")
	}
}

// finishLink ends a change to a link and returns to the view it came from.
func (s *Server) finishLink(c *gin.Context, link links.Link, err error, done string) {
	if err != nil {
		s.linkRefused(c, link, err)
		return
	}
	back, err := url.Parse(safeNext(c.Request.PostForm.Get("back")))
	if err != nil {
		back = &url.URL{Path: "/app"}
	}
	query := back.Query()
	query.Set("done", done)
	back.RawQuery = query.Encode()
	c.Redirect(http.StatusSeeOther, back.String())
}

// pathLink loads the link named in the path, or ends the request. Someone
// else's link looks the same as one that does not exist.
func (s *Server) pathLink(c *gin.Context) (links.Link, bool) {
	id, err := strconv.ParseInt(c.Param("id"), 10, 64)
	if err != nil {
		s.notFound(c)
		return links.Link{}, false
	}
	actor, _ := currentUser(c)
	link, err := s.links.Get(c.Request.Context(), actor, id)
	if err != nil {
		s.refused(c, err)
		return links.Link{}, false
	}
	return link, true
}

// refusal is the page for a change to a link that this person may see but not
// make.
type refusal struct{ Text, Back string }

// linkRefused explains why a change to a link was refused. Errors that are not
// about the link's owner or a hold go to refused.
func (s *Server) linkRefused(c *gin.Context, link links.Link, err error) {
	var text string
	switch {
	case errors.Is(err, links.ErrOwnerOnly):
		text = "Only " + link.OwnerName + " can change this link. You can switch it off or on."
	case errors.Is(err, links.ErrHeld):
		text = s.heldText(link) + " Ask an admin to switch it on."
	default:
		s.refused(c, err)
		return
	}
	c.Abort()
	if c.GetHeader("HX-Request") != "" { // htmx shows no error pages; the link page says why
		c.Header("HX-Redirect", linkPath(link.ID))
	}
	s.render(c, http.StatusForbidden, "link_refused.html",
		view{Title: "You cannot do this", Narrow: true, Data: refusal{Text: text, Back: linkPath(link.ID)}})
}

// heldText says who held a link and when.
func (s *Server) heldText(link links.Link) string {
	who := "An admin"
	if link.HeldBy != "" {
		who = link.HeldBy
	}
	if link.HeldAt == nil { // held after the page loaded the link
		return who + " switched this link off."
	}
	return who + " switched this link off on " + link.HeldAt.In(s.zone).Format(timeFormat) + "."
}

func linkPath(id int64) string { return "/app/links/" + strconv.FormatInt(id, 10) }

type linkPageData struct {
	form      // the reason, when a disable came back with a problem
	Link      links.Link
	Own       bool
	MayEnable bool
	AskReason bool   // a disable would hold the link: ask why
	Held      string // who held the link and when, or ""
	Address   string // where visitors arrive
	QRText    string // what the QR code contains
	Warning   string // why the code should not be printed, or ""
	Sizes     []int
	Done      string
	Stats     figuresSection
}

// FallbackAlone is shown beside a fallback address without an expiry.
func (linkPageData) FallbackAlone() string { return fallbackAlone }

// maxReason matches the reason rules in package links.
const maxReason = 200

// ReasonField is the optional reason for holding someone else's link.
func (d linkPageData) ReasonField() field {
	out := d.Optional("reason", "Reason (optional)", "Shown to "+d.Link.OwnerName+".")
	out.Max = maxReason
	return out
}

// showLink is the link's own page, with its QR code.
func (s *Server) showLink(c *gin.Context) {
	if link, ok := s.pathLink(c); ok {
		s.renderLinkPage(c, http.StatusOK, link, form{Values: url.Values{}})
	}
}

func (s *Server) renderLinkPage(c *gin.Context, status int, link links.Link, f form) {
	actor, _ := currentUser(c)
	data := linkPageData{
		form: f, Link: link, Own: link.MayChange(actor), MayEnable: link.MayEnable(actor),
		AskReason: link.MayHold(actor), Address: destination.Final(link.Destination, link.UTM),
		QRText: qrcode.Content(s.baseURL, link.Slug), Warning: qrcode.PrintWarning(s.baseURL), Sizes: qrcode.Sizes,
		Done: linkDone[c.Query("done")],
	}
	title := link.Title
	if title == "" {
		title = link.Slug
	}
	if link.Held() {
		data.Held = s.heldText(link)
	}
	asked := askedRange(c)
	figures, err := s.analytics.OfLink(c.Request.Context(), actor, link.ID, asked)
	if data.Stats, err = newFiguresSection(asked, figures, err, linkPath(link.ID)+"/clicks.csv", links.Filter{}); err != nil {
		s.refused(c, err)
		return
	}
	if data.Stats.Problems != nil {
		status = http.StatusUnprocessableEntity
	}
	s.render(c, status, "link.html", view{Title: title, Data: data, Chart: data.Stats.hasChart()})
}
