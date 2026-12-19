package handler

import (
	"RAFT_Service/internal/model"
	"RAFT_Service/internal/service"
	"encoding/json"
	"net/http"
	"strconv"

	"github.com/gin-gonic/gin"
	"github.com/rs/zerolog"
	"github.com/rs/zerolog/log"
)

type Handler struct {
	service *service.NodeService
	logger  zerolog.Logger
}

func NewHandler(service *service.NodeService) *Handler {

	return &Handler{
		service: service,
		logger: log.With().
			Str("component", "http").
			Logger(),
	}
}

func (h *Handler) HandleSet(c *gin.Context) {
	var setReq struct {
		Key   string          `json:"key" binding:"required"`
		Value json.RawMessage `json:"value" binding:"required"`
	}

	// Attach the parsed key to this request's access log, including failed sets.
	err := c.ShouldBindJSON(&setReq)
	c.Set("set_key", setReq.Key)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{
			"error": err.Error(),
		})
		return
	}

	cmd := model.Command{
		Op:    "set",
		Key:   setReq.Key,
		Value: string(setReq.Value),
	}

	result, err := h.service.Set(cmd)
	if err != nil {
		h.logger.Error().
			Err(err).
			Msg("failed to apply command")

		c.JSON(http.StatusInternalServerError, gin.H{
			"error": err.Error(),
		})
		return
	}

	c.JSON(http.StatusOK, gin.H{
		"status": "ok",
		"index":  result.Index,
		"term":   result.Term,
	})
}

func (h *Handler) HandleGet(c *gin.Context) {
	key := c.Query("key")

	if key == "" {
		data := h.service.GetAll()

		c.JSON(http.StatusOK, data)
		return
	}

	value, ok := h.service.Get(key)
	if !ok {
		c.JSON(http.StatusNotFound, gin.H{
			"error": "key not found",
		})
		return
	}

	c.JSON(http.StatusOK, gin.H{
		"key":   key,
		"value": value,
	})
}

func (h *Handler) HandleCount(c *gin.Context) {
	c.JSON(http.StatusOK, gin.H{"count": h.service.Count()})
}

func (h *Handler) HandleJoin(c *gin.Context) {
	var req service.JoinRequest

	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{
			"error": err.Error(),
		})
		return
	}

	if err := h.service.Join(req); err != nil {
		h.logger.Error().
			Err(err).
			Msg("failed to join node")

		c.JSON(http.StatusInternalServerError, gin.H{
			"error": err.Error(),
		})
		return
	}

	h.logger.Info().
		Str("node_id", req.NodeID).
		Msg("node joined")

	c.JSON(http.StatusOK, gin.H{
		"status": "ok",
	})
}

func (h *Handler) HandleStatus(c *gin.Context) {
	c.JSON(http.StatusOK, h.service.Status())
}

func (h *Handler) HandleLeader(c *gin.Context) {
	response, statusCode := h.service.Leader()
	c.JSON(statusCode, response)
}

func (h *Handler) HandleDelete(c *gin.Context) {
	var delReq struct {
		Key string `json:"key" binding:"required"`
	}

	if err := c.ShouldBindJSON(&delReq); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{
			"error": err.Error(),
		})
		return
	}

	cmd := model.Command{
		Op:  "delete",
		Key: delReq.Key,
	}

	result, err := h.service.Delete(cmd)
	if err != nil {
		h.logger.Error().
			Err(err).
			Msg("failed to apply command")

		c.JSON(http.StatusInternalServerError, gin.H{
			"error": err.Error(),
		})
		return
	}

	h.logger.Info().
		Str("key", delReq.Key).
		Msg("key removed")

	c.JSON(http.StatusOK, gin.H{
		"status": "ok",
		"index":  result.Index,
		"term":   result.Term,
	})
}

//func (h *Handler) HandleHealth(context *gin.Context) {
//
//}

// HandleChanges returns a page of commands with indexes greater than the cursor.
func (h *Handler) HandleChanges(c *gin.Context) {
	// Validate the cursor and bound the response size.
	index, err := strconv.ParseUint(c.DefaultQuery("index", "0"), 10, 64)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "index must be a non-negative integer"})
		return
	}
	limit, err := strconv.Atoi(c.DefaultQuery("limit", "100"))
	if err != nil || limit < 1 || limit > 1000 {
		c.JSON(http.StatusBadRequest, gin.H{"error": "limit must be between 1 and 1000"})
		return
	}

	// Read a bounded page from this node's retained, applied Raft log.
	page, err := h.service.Changes(index, limit)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "failed to read change log"})
		return
	}
	c.JSON(http.StatusOK, page)
}

func (h *Handler) HandleGetChange(c *gin.Context) {
	// Exact lookup requires a positive Raft log index.
	index, err := strconv.ParseUint(c.Param("index"), 10, 64)
	if err != nil || index == 0 {
		c.JSON(http.StatusBadRequest, gin.H{"error": "index must be a positive integer"})
		return
	}
	change, ok, err := h.service.GetChange(index)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "failed to read change log"})
		return
	}
	if !ok {
		c.JSON(http.StatusNotFound, gin.H{"error": "change not found"})
		return
	}
	c.JSON(http.StatusOK, change)
}
