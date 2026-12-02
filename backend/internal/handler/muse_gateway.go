package handler

import (
	"encoding/base64"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"strings"

	middleware2 "github.com/Wei-Shaw/sub2api/internal/server/middleware"
	"github.com/Wei-Shaw/sub2api/internal/service"
	"github.com/gin-gonic/gin"
)

// MuseGatewayHandler serves the public image and video API for Meta Muse.
type MuseGatewayHandler struct {
	media *service.MuseMediaService
}

func NewMuseGatewayHandler(media *service.MuseMediaService) *MuseGatewayHandler {
	return &MuseGatewayHandler{media: media}
}

func (h *MuseGatewayHandler) Images(c *gin.Context) {
	apiKey, ok := middleware2.GetAPIKeyFromContext(c)
	if !ok || apiKey == nil {
		writeMuseError(c, http.StatusUnauthorized, "authentication is required")
		return
	}
	body, err := readMuseBody(c)
	if err != nil {
		writeMuseError(c, http.StatusBadRequest, "invalid request body")
		return
	}
	edit := strings.HasSuffix(c.FullPath(), "/edits") || strings.Contains(c.Request.URL.Path, "/images/edits")
	result, err := h.media.GenerateImage(c.Request.Context(), apiKey, body, edit)
	if err != nil {
		writeMuseError(c, museHTTPStatus(err), servicePublic(err))
		return
	}
	item := gin.H{"revised_prompt": body["prompt"]}
	if result.B64 != "" {
		item["b64_json"] = result.B64
	} else {
		item["url"] = result.URL
	}
	c.JSON(http.StatusOK, gin.H{"created": result.Created, "data": []gin.H{item}})
}

func (h *MuseGatewayHandler) CreateVideo(c *gin.Context) {
	apiKey, ok := middleware2.GetAPIKeyFromContext(c)
	if !ok || apiKey == nil {
		writeMuseError(c, http.StatusUnauthorized, "authentication is required")
		return
	}
	body, err := readMuseBody(c)
	if err != nil {
		writeMuseError(c, http.StatusBadRequest, "invalid request body")
		return
	}
	task, err := h.media.CreateVideo(c.Request.Context(), apiKey, body)
	if err != nil {
		writeMuseError(c, museHTTPStatus(err), servicePublic(err))
		return
	}
	c.JSON(http.StatusOK, museVideoJSON(task))
}

func (h *MuseGatewayHandler) OwnsVideo(c *gin.Context) bool {
	if h == nil || h.media == nil {
		return false
	}
	id := c.Param("request_id")
	if id == "" {
		id = c.Param("id")
	}
	return strings.HasPrefix(id, "vid_")
}

func (h *MuseGatewayHandler) GetVideo(c *gin.Context) {
	h.video(c, false)
}

func (h *MuseGatewayHandler) Content(c *gin.Context) {
	h.video(c, true)
}

func (h *MuseGatewayHandler) video(c *gin.Context, content bool) {
	apiKey, ok := middleware2.GetAPIKeyFromContext(c)
	if !ok || apiKey == nil {
		writeMuseError(c, http.StatusUnauthorized, "authentication is required")
		return
	}
	id := c.Param("request_id")
	task, err := h.media.GetOwnedVideo(c.Request.Context(), id, apiKey.UserID, apiKey.ID)
	if err != nil {
		writeMuseError(c, http.StatusNotFound, "video not found")
		return
	}
	if task.Status == service.MuseTaskQueued || task.Status == service.MuseTaskInProgress {
		updated, err := h.media.RefreshVideo(c.Request.Context(), task)
		if err == nil && updated != nil {
			task = updated
		}
	}
	if content {
		switch task.Status {
		case service.MuseTaskExpired:
			writeMuseError(c, http.StatusGone, "video has expired")
		case service.MuseTaskCompleted:
			if task.PublicURL == "" {
				writeMuseError(c, http.StatusNotFound, "video is not available")
				return
			}
			c.Redirect(http.StatusFound, task.PublicURL)
		default:
			writeMuseError(c, http.StatusNotFound, "video is not ready")
		}
		return
	}
	c.JSON(http.StatusOK, museVideoJSON(task))
}

func museVideoJSON(task *service.MuseMediaTask) gin.H {
	body := gin.H{
		"id": task.ID, "object": "video", "model": task.Model, "status": task.Status,
		"progress": task.Progress, "created_at": task.CreatedAt.Unix(),
	}
	if task.CompletedAt != nil {
		body["completed_at"] = task.CompletedAt.Unix()
	}
	if task.ExpiresAt != nil {
		body["expires_at"] = task.ExpiresAt.Unix()
	}
	if task.PublicURL != "" {
		body["video_url"] = task.PublicURL
	}
	if task.Error != "" {
		body["error"] = gin.H{"message": task.Error, "type": "invalid_request_error"}
	}
	return body
}

func readMuseBody(c *gin.Context) (map[string]any, error) {
	if strings.Contains(c.GetHeader("Content-Type"), "multipart/form-data") {
		if err := c.Request.ParseMultipartForm(32 << 20); err != nil {
			return nil, err
		}
		body := map[string]any{
			"prompt": c.PostForm("prompt"),
			"model":  c.PostForm("model"),
			"size":   c.PostForm("size"),
		}
		if ratio := strings.TrimSpace(c.PostForm("aspect_ratio")); ratio != "" {
			body["aspect_ratio"] = ratio
		}
		if ref := strings.TrimSpace(c.PostForm("reference_image_url")); ref != "" {
			body["reference_image_url"] = ref
		}
		if duration := strings.TrimSpace(c.PostForm("duration")); duration != "" {
			body["duration"] = duration
		}
		var images []any
		if c.Request.MultipartForm != nil {
			for _, files := range c.Request.MultipartForm.File {
				for _, header := range files {
					file, err := header.Open()
					if err != nil {
						continue
					}
					raw, _ := io.ReadAll(io.LimitReader(file, 40<<20))
					_ = file.Close()
					if len(raw) == 0 {
						continue
					}
					images = append(images, "data:application/octet-stream;base64,"+base64.StdEncoding.EncodeToString(raw))
				}
			}
		}
		if len(images) > 0 {
			body["images"] = images
		}
		return body, nil
	}
	if c.Request.Body == nil {
		return map[string]any{}, nil
	}
	raw, err := io.ReadAll(io.LimitReader(c.Request.Body, 32<<20))
	if err != nil {
		return nil, err
	}
	if len(strings.TrimSpace(string(raw))) == 0 {
		return map[string]any{}, nil
	}
	var body map[string]any
	if err := json.Unmarshal(raw, &body); err != nil {
		return nil, err
	}
	return body, nil
}

func writeMuseError(c *gin.Context, status int, message string) {
	if status == http.StatusPaymentRequired || strings.Contains(strings.ToLower(message), "insufficient balance") {
		status = http.StatusPaymentRequired
		message = "Insufficient balance"
	}
	c.JSON(status, gin.H{"error": gin.H{"message": message, "type": "invalid_request_error", "code": status}})
}

func museHTTPStatus(err error) int {
	if err == nil {
		return http.StatusBadGateway
	}
	var invalid *service.MuseInvalidRequestError
	if errors.As(err, &invalid) {
		return http.StatusBadRequest
	}
	if strings.Contains(strings.ToLower(err.Error()), "insufficient balance") {
		return http.StatusPaymentRequired
	}
	if strings.Contains(strings.ToLower(err.Error()), "not available") || strings.Contains(strings.ToLower(err.Error()), "disabled") {
		return http.StatusNotFound
	}
	return http.StatusBadGateway
}

func servicePublic(err error) string {
	if err == nil {
		return "SuJin AI could not complete this request"
	}
	message := err.Error()
	message = strings.ReplaceAll(message, "muse2api", "SuJin AI")
	message = strings.ReplaceAll(message, "sub2api", "SuJin AI")
	return message
}
