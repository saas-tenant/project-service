package handler

import (
	"crypto/rand"
	"encoding/hex"
	"fmt"
	"io"
	"log"
	"mime"
	"path"
	"strconv"

	"net/http"
	"path/filepath"
	"strings"

	"github.com/gin-gonic/gin"
	"github.com/saas-tenant/project-service/internal/middleware"
	"github.com/saas-tenant/project-service/internal/storage"
)

const maxFileSize = 10 * 1024 * 1024 // 10 MB

type FileHandler struct {
	storage *storage.MinIOStorage
}
type FileUploadResponse struct {
	URL      string `json:"url"`
	FileName string `json:"file_name"`
}

type FileResponse struct {
	ObjectKey    string `json:"object_key"`
	Filename     string `json:"filename"`
	Size         int64  `json:"size"`
	LastModified string `json:"last_modified"`
}

type ErrorResponse struct {
	Error string `json:"error"`
}

func NewFileHandler(storage *storage.MinIOStorage) *FileHandler {
	return &FileHandler{
		storage: storage,
	}
}

// FindAll godoc
// @Summary      List files
// @Description  Returns all files accessible to the authenticated tenant
// @Tags         files
// @Produce      json
// @Security     BearerAuth
// @Success      200      {array}   FileResponse
// @Failure      401      {object}  ErrorResponse
// @Router       /files [get]
func (h *FileHandler) List(c *gin.Context) {
	// 1. Get verified tenant ID from JWT middleware.
	tenantIDValue, exists := c.Get(middleware.TenantContextKey)
	if !exists {
		c.JSON(http.StatusUnauthorized, gin.H{
			"error": "Tenant context missing",
		})
		return
	}

	tenantID, ok := tenantIDValue.(string)
	if !ok || tenantID == "" {
		c.JSON(http.StatusUnauthorized, gin.H{
			"error": "Invalid tenant context",
		})
		return
	}

	// 2. Build tenant-specific prefix on the server.
	prefix := "tenants/" + tenantID + "/files/"

	// 3. List files from MinIO.
	objects, err := h.storage.List(c.Request.Context(), prefix)
	if err != nil {
		log.Printf("Failed to list files: %v", err)

		c.JSON(http.StatusInternalServerError, gin.H{
			"error": "Failed to list files",
		})
		return
	}

	// 4. Build response.
	files := make([]gin.H, 0, len(objects))

	for _, object := range objects {
		files = append(files, gin.H{
			"object_key":    object.Key,
			"filename":      path.Base(object.Key),
			"size":          object.Size,
			"last_modified": object.LastModified,
		})
	}

	c.JSON(http.StatusOK, gin.H{
		"files": files,
		"total": len(files),
	})
}

// Upload godoc
// @Summary      Upload a file
// @Description  Uploads a file to object storage
// @Tags         files
// @Accept       multipart/form-data
// @Produce      json
// @Security     BearerAuth
// @Param        file     formData  file  true  "File to upload"
// @Success      201      {object}  FileUploadResponse
// @Failure      400      {object}  ErrorResponse
// @Failure      401      {object}  ErrorResponse
// @Router       /files/upload [post]
func (h *FileHandler) Upload(c *gin.Context) {
	log.Println(c.Request.Header.Values("Content-Type"))
	// 1. Get verified tenant ID from JWT middleware.
	tenantIDValue, exists := c.Get(middleware.TenantContextKey)
	if !exists {
		c.JSON(http.StatusUnauthorized, gin.H{
			"error": "Tenant context missing",
		})
		return
	}

	tenantID, ok := tenantIDValue.(string)
	if !ok || tenantID == "" {
		c.JSON(http.StatusUnauthorized, gin.H{
			"error": "Invalid tenant context",
		})
		return
	}

	// 2. Limit the request body size.
	c.Request.Body = http.MaxBytesReader(
		c.Writer,
		c.Request.Body,
		maxFileSize,
	)

	// 3. Read uploaded file from multipart form.
	fileHeader, err := c.FormFile("file")
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{
			"error":   "File is required",
			"details": err.Error(),
		})
		return
	}

	if fileHeader.Size > maxFileSize {
		c.JSON(http.StatusRequestEntityTooLarge, gin.H{
			"error": "File exceeds maximum size of 10 MB",
		})
		return
	}

	// 4. Open uploaded file.
	file, err := fileHeader.Open()
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{
			"error": "Failed to open uploaded file",
		})
		return
	}
	defer file.Close()

	// 5. Detect content type using actual file content.
	buffer := make([]byte, 512)
	n, err := file.Read(buffer)
	if err != nil && err != io.EOF {
		c.JSON(http.StatusInternalServerError, gin.H{
			"error": "Failed to read uploaded file",
		})
		return
	}

	contentType := http.DetectContentType(buffer[:n])

	// Return file reader to the beginning.
	if _, err := file.Seek(0, io.SeekStart); err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{
			"error": "Failed to process uploaded file",
		})
		return
	}

	// 6. Generate a unique object ID.
	randomBytes := make([]byte, 16)
	if _, err := rand.Read(randomBytes); err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{
			"error": "Failed to generate file ID",
		})
		return
	}

	fileID := hex.EncodeToString(randomBytes)

	// 7. Preserve the file extension.
	extension := strings.ToLower(filepath.Ext(fileHeader.Filename))

	// 8. Build tenant-isolated object key.
	objectKey := fmt.Sprintf(
		"tenants/%s/files/%s%s",
		tenantID,
		fileID,
		extension,
	)

	// 9. Upload to MinIO.
	info, err := h.storage.Upload(
		c.Request.Context(),
		objectKey,
		file,
		fileHeader.Size,
		contentType,
	)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{
			"error": "Failed to upload file",
		})
		return
	}

	// 10. Return upload information.
	c.JSON(http.StatusCreated, gin.H{
		"id":           fileID,
		"filename":     filepath.Base(fileHeader.Filename),
		"object_key":   objectKey,
		"content_type": contentType,
		"size":         info.Size,
		"bucket":       info.Bucket,
	})
}

// Download godoc
// @Summary      Download a file
// @Description  Downloads a file from object storage for the authenticated tenant
// @Tags         files
// @Produce      application/octet-stream
// @Produce      json
// @Security     BearerAuth
// @Param        object_key  query     string  true   "Object storage key (e.g., tenants/{tenant_id}/files/...)"
// @Success      200         {file}    binary  "Downloaded file stream"
// @Failure      400         {object}  ErrorResponse
// @Failure      401         {object}  ErrorResponse
// @Failure      403         {object}  ErrorResponse
// @Failure      404         {object}  ErrorResponse
// @Router       /files/download [get]
func (h *FileHandler) Download(c *gin.Context) {
	// 1. Get verified tenant ID from JWT middleware.
	tenantIDValue, exists := c.Get(middleware.TenantContextKey)
	if !exists {
		c.JSON(http.StatusUnauthorized, gin.H{
			"error": "Tenant context missing",
		})
		return
	}

	tenantID, ok := tenantIDValue.(string)
	if !ok || tenantID == "" {
		c.JSON(http.StatusUnauthorized, gin.H{
			"error": "Invalid tenant context",
		})
		return
	}

	// 2. Get object key from query parameter.
	objectKey := c.Query("object_key")
	if objectKey == "" {
		c.JSON(http.StatusBadRequest, gin.H{
			"error": "object_key is required",
		})
		return
	}

	// 3. Enforce tenant isolation.
	expectedPrefix := "tenants/" + tenantID + "/files/"

	if !strings.HasPrefix(objectKey, expectedPrefix) {
		c.JSON(http.StatusForbidden, gin.H{
			"error": "Access denied to this file",
		})
		return
	}

	// Prevent path traversal.
	if strings.Contains(objectKey, "..") {
		c.JSON(http.StatusBadRequest, gin.H{
			"error": "Invalid object key",
		})
		return
	}

	// 4. Retrieve object from MinIO.
	object, info, err := h.storage.Download(
		c.Request.Context(),
		objectKey,
	)
	if err != nil {
		c.JSON(http.StatusNotFound, gin.H{
			"error": "File not found",
		})
		return
	}
	defer object.Close()

	// 5. Prepare response headers.
	contentType := info.ContentType
	if contentType == "" {
		contentType = "application/octet-stream"
	}

	filename := path.Base(objectKey)

	c.Header("Content-Type", contentType)
	c.Header("Content-Length", strconv.FormatInt(info.Size, 10))
	c.Header("Content-Disposition", mime.FormatMediaType(
		"attachment",
		map[string]string{"filename": filename},
	))
	c.Header("Cache-Control", "private, no-store")

	// 6. Stream file directly to the client.
	c.Status(http.StatusOK)

	if _, err := io.Copy(c.Writer, object); err != nil {
		log.Printf("File download stream failed: %v", err)
	}
}
