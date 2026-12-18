package api

import (
	"crypto/rand"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"mime"
	"net/http"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"unicode/utf8"

	"bugflow/internal/store"
)

const (
	maxAttachmentBytes = 10 << 20
	maxAttachmentJSON  = 16 << 20
	maxFilenameRunes   = 120
	attachmentsDirName = "attachments"
)

var attachmentExtByMime = map[string]string{
	"image/png":  ".png",
	"image/jpeg": ".jpg",
	"image/gif":  ".gif",
	"image/webp": ".webp",
}

func sanitizeAttachmentFilename(name, mimeType string) string {
	name = strings.TrimSpace(name)
	name = strings.ReplaceAll(name, "\\", "/")
	name = filepath.Base(name)
	if name == "." || name == "/" || name == "" {
		name = "pasted-image" + attachmentExtByMime[mimeType]
	}
	name = strings.Map(func(r rune) rune {
		if r == 0 || r == '/' || r == '\\' || r == '"' || r == '\n' || r == '\r' || r == '\t' {
			return -1
		}
		return r
	}, name)
	if utf8.RuneCountInString(name) > maxFilenameRunes {
		ext := filepath.Ext(name)
		base := []rune(strings.TrimSuffix(name, ext))
		if len(base) > maxFilenameRunes-len(ext) {
			base = base[:maxFilenameRunes-len(ext)]
		}
		name = string(base) + ext
	}
	if name == "" {
		name = "pasted-image" + attachmentExtByMime[mimeType]
	}
	return name
}

func randomAttachmentName() string {
	b := make([]byte, 8)
	if _, err := rand.Read(b); err != nil {
		return fmt.Sprintf("%d", os.Getpid())
	}
	return hex.EncodeToString(b)
}

func (s *Server) handleUploadAttachment(w http.ResponseWriter, r *http.Request) {
	ticketID, err := parseID(r, "id")
	if err != nil {
		writeErr(w, http.StatusBadRequest, "invalid_id", err.Error())
		return
	}
	t, err := s.st.GetTicket(ticketID)
	if err != nil {
		s.mapError(w, err)
		return
	}
	if t == nil {
		writeErr(w, http.StatusNotFound, "not_found", "工单不存在")
		return
	}
	body := http.MaxBytesReader(w, r.Body, maxAttachmentJSON)
	raw, err := io.ReadAll(body)
	if err != nil {
		writeErr(w, http.StatusRequestEntityTooLarge, "attachment_too_large", "图片过大（单张上限 10MB）")
		return
	}
	var req struct {
		Filename   string `json:"filename"`
		MimeType   string `json:"mime_type"`
		DataBase64 string `json:"data_base64"`
	}
	if err := json.Unmarshal(raw, &req); err != nil {
		writeErr(w, http.StatusBadRequest, "invalid_body", "请求 JSON 格式错误："+err.Error())
		return
	}
	dataB64 := strings.TrimSpace(req.DataBase64)
	if idx := strings.Index(dataB64, ","); strings.HasPrefix(dataB64, "data:") && idx >= 0 {
		dataB64 = dataB64[idx+1:]
	}
	if dataB64 == "" {
		writeErr(w, http.StatusBadRequest, "validation_error", "图片数据不能为空")
		return
	}
	if len(dataB64) > (maxAttachmentBytes*4)/3+1024 {
		writeErr(w, http.StatusRequestEntityTooLarge, "attachment_too_large", "图片过大（单张上限 10MB）")
		return
	}
	data, err := base64.StdEncoding.DecodeString(dataB64)
	if err != nil {
		writeErr(w, http.StatusBadRequest, "validation_error", "图片 base64 数据无效")
		return
	}
	if len(data) == 0 {
		writeErr(w, http.StatusBadRequest, "validation_error", "图片内容为空")
		return
	}
	if len(data) > maxAttachmentBytes {
		writeErr(w, http.StatusRequestEntityTooLarge, "attachment_too_large", "图片过大（单张上限 10MB）")
		return
	}
	mimeType := http.DetectContentType(data)
	ext, ok := attachmentExtByMime[mimeType]
	if !ok {
		writeErr(w, http.StatusBadRequest, "validation_error", "仅支持 PNG / JPEG / GIF / WebP 图片")
		return
	}
	filename := sanitizeAttachmentFilename(req.Filename, mimeType)

	dataDir, err := filepath.Abs(s.cfg.DataDir)
	if err != nil {
		dataDir = s.cfg.DataDir
	}
	dir := filepath.Join(dataDir, attachmentsDirName, strconv.FormatInt(ticketID, 10))
	if err := os.MkdirAll(dir, 0o750); err != nil {
		s.mapError(w, err)
		return
	}
	filePath := filepath.Join(dir, randomAttachmentName()+ext)
	if err := os.WriteFile(filePath, data, 0o600); err != nil {
		s.mapError(w, err)
		return
	}
	att, err := s.st.AddAttachment(&store.Attachment{
		TicketID:  ticketID,
		Filename:  filename,
		MimeType:  mimeType,
		SizeBytes: int64(len(data)),
		FilePath:  filePath,
	})
	if err != nil {
		_ = os.Remove(filePath)
		s.mapError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"attachment": att})
}

func (s *Server) handleGetAttachmentContent(w http.ResponseWriter, r *http.Request) {
	id, err := parseID(r, "id")
	if err != nil {
		writeErr(w, http.StatusBadRequest, "invalid_id", err.Error())
		return
	}
	att, err := s.st.GetAttachment(id)
	if err != nil {
		s.mapError(w, err)
		return
	}
	if att == nil {
		writeErr(w, http.StatusNotFound, "not_found", "附件不存在")
		return
	}
	f, err := os.Open(att.FilePath)
	if err != nil {
		writeErr(w, http.StatusNotFound, "attachment_file_missing", "附件文件不存在")
		return
	}
	defer f.Close()
	st, err := f.Stat()
	if err != nil || st.IsDir() {
		writeErr(w, http.StatusNotFound, "attachment_file_missing", "附件文件不可读")
		return
	}
	w.Header().Set("Content-Type", att.MimeType)
	w.Header().Set("X-Content-Type-Options", "nosniff")
	w.Header().Set("Cache-Control", "private, max-age=31536000, immutable")
	disp := mime.FormatMediaType("inline", map[string]string{"filename": att.Filename})
	if disp != "" {
		w.Header().Set("Content-Disposition", disp)
	}
	http.ServeContent(w, r, att.Filename, st.ModTime(), f)
}
