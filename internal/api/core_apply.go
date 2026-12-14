package api

import (
	"errors"
	"fmt"
	"net/http"

	"github.com/openmili/openmili-vpn/internal/store"
)

func writeStoreError(w http.ResponseWriter, err error) bool {
	if err == nil {
		return true
	}
	if errors.Is(err, store.ErrNotFound) {
		writeErr(w, http.StatusNotFound, "record not found")
	} else {
		writeErr(w, http.StatusInternalServerError, "save configuration failed")
	}
	return false
}

func (s *Server) applyCore(w http.ResponseWriter) bool {
	if err := s.coreMgr.Reload(); err != nil {
		w.Header().Set("X-OpenMili-Core-Status", "pending")
		writeJSON(w, http.StatusServiceUnavailable, map[string]any{
			"error": "configuration saved; sing-box could not apply it (see core logs)",
			"saved": true, "applied": false,
		})
		return false
	}
	w.Header().Set("X-OpenMili-Core-Status", s.coreMgr.ApplyStatus())
	return true
}

func (s *Server) validOutboundReference(w http.ResponseWriter, tag string) bool {
	if tag == "" || tag == "direct" || tag == "block" {
		return true
	}
	tags, err := s.coreMgr.AvailableOutboundTags()
	if err != nil {
		writeErr(w, http.StatusServiceUnavailable, "could not validate outbound reference")
		return false
	}
	if !tags[tag] {
		writeErr(w, http.StatusBadRequest, fmt.Sprintf("outbound %q is not available", tag))
		return false
	}
	return true
}

func optionalOutbound(tag *string) string {
	if tag == nil {
		return ""
	}
	return *tag
}
