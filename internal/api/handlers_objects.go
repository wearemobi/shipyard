package api

import (
	"net/http"

	"github.com/wearemobi/shipyard/internal/core"
)

type linkRemovedResponse struct {
	Src      string        `json:"src"`
	LinkType core.LinkType `json:"link_type"`
	Dst      string        `json:"dst"`
	Removed  bool          `json:"removed"`
}

type createLinkRequest struct {
	LinkType core.LinkType `json:"link_type"`
	DstKey   string        `json:"dst_key"`
}

func (s *Server) handleObjectGet(w http.ResponseWriter, r *http.Request) {
	app, ok := s.requestApp(w, r)
	if !ok {
		return
	}
	version, err := optionalVersionFromQuery(r)
	if err != nil {
		writeFailure(w, err)
		return
	}
	detail, err := app.GetObject(r.Context(), r.PathValue("key"), version)
	if err != nil {
		writeFailure(w, err)
		return
	}
	setETag(w, detail.Item.Version)
	writeData(w, http.StatusOK, *detail)
}

func (s *Server) handleObjectLog(w http.ResponseWriter, r *http.Request) {
	app, ok := s.requestApp(w, r)
	if !ok {
		return
	}
	key := r.PathValue("key")
	last, err := parseLastQuery(r)
	if err != nil {
		writeFailure(w, err)
		return
	}
	activities, err := app.Log(r.Context(), &key, last)
	if err != nil {
		writeFailure(w, err)
		return
	}
	writeData(w, http.StatusOK, activities)
}

func (s *Server) handleObjectExpand(w http.ResponseWriter, r *http.Request) {
	app, ok := s.requestApp(w, r)
	if !ok {
		return
	}
	expanded, err := app.Expand(r.Context(), r.PathValue("key"))
	if err != nil {
		writeFailure(w, err)
		return
	}
	writeData(w, http.StatusOK, *expanded)
}

func (s *Server) handleObjectLinks(w http.ResponseWriter, r *http.Request) {
	app, ok := s.requestApp(w, r)
	if !ok {
		return
	}
	detail, err := app.GetObject(r.Context(), r.PathValue("key"), nil)
	if err != nil {
		writeFailure(w, err)
		return
	}
	links := detail.Links
	if links == nil {
		links = []core.Link{}
	}
	writeData(w, http.StatusOK, links)
}

func (s *Server) handleObjectLinkCreate(w http.ResponseWriter, r *http.Request) {
	app, ok := s.requestApp(w, r)
	if !ok {
		return
	}
	var req createLinkRequest
	if err := decodeJSON(w, r, &req); err != nil {
		writeFailure(w, err)
		return
	}
	link, err := app.Link(r.Context(), r.PathValue("key"), req.LinkType, req.DstKey)
	if err != nil {
		writeFailure(w, err)
		return
	}
	writeData(w, http.StatusCreated, *link)
}

func (s *Server) handleObjectLinkDelete(w http.ResponseWriter, r *http.Request) {
	app, ok := s.requestApp(w, r)
	if !ok {
		return
	}
	src := r.PathValue("key")
	linkType := core.LinkType(r.PathValue("link_type"))
	dst := r.PathValue("dst_key")
	if err := app.Unlink(r.Context(), src, linkType, dst); err != nil {
		writeFailure(w, err)
		return
	}
	writeData(w, http.StatusOK, linkRemovedResponse{
		Src:      src,
		LinkType: linkType,
		Dst:      dst,
		Removed:  true,
	})
}
