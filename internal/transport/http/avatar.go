package http

import (
	"bytes"
	"database/sql"
	"errors"
	"fmt"
	"image"
	"image/color"
	_ "image/gif"
	"image/jpeg"
	"image/png"
	"io"
	"math"
	"net/http"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"
)

const maxAvatarBytes = 12 << 20

const (
	msgAvatarSaved      = "Фото профиля сохранено."
	msgAvatarDeleted    = "Фото профиля удалено."
	msgAvatarChooseFile = "Выберите изображение для аватара."
	msgAvatarTooLarge   = "Изображение должно быть не больше 12 МБ."
	msgAvatarInvalid    = "Поддерживаются изображения PNG, JPG, GIF или WebP."
	msgAvatarSaveFailed = "Не удалось сохранить фото профиля."
	msgAvatarDelFailed  = "Не удалось удалить фото профиля."
)

// avatarUpload saves a new avatar only for the signed-in user. There is no
// administrator endpoint for changing someone else's avatar.
func (h *Handler) avatarUpload(w http.ResponseWriter, r *http.Request) {
	session := h.currentUser(r)

	file, _, err := r.FormFile("avatar")
	if err != nil {
		var tooLarge *http.MaxBytesError
		if errors.As(err, &tooLarge) {
			h.profileTemplate(
				w, r, "profile_edit.html", msgProfileEditTitle, msgAvatarTooLarge,
			)
			return
		}

		h.profileTemplate(
			w, r, "profile_edit.html", msgProfileEditTitle, msgAvatarChooseFile,
		)
		return
	}
	defer file.Close()

	data, err := io.ReadAll(io.LimitReader(file, maxAvatarBytes+1))
	if err != nil {
		h.logger.Printf("read avatar upload: %v", err)
		h.profileTemplate(
			w, r, "profile_edit.html", msgProfileEditTitle, msgAvatarSaveFailed,
		)
		return
	}
	if len(data) == 0 {
		h.profileTemplate(
			w, r, "profile_edit.html", msgProfileEditTitle, msgAvatarChooseFile,
		)
		return
	}
	if len(data) > maxAvatarBytes {
		h.profileTemplate(
			w, r, "profile_edit.html", msgProfileEditTitle, msgAvatarTooLarge,
		)
		return
	}

	contentType := http.DetectContentType(data)
	if _, ok := avatarExtension(contentType); !ok {
		h.profileTemplate(
			w, r, "profile_edit.html", msgProfileEditTitle, msgAvatarInvalid,
		)
		return
	}

	normalized, extension, err := normalizeAvatarImage(data, contentType)
	if err != nil {
		h.profileTemplate(
			w, r, "profile_edit.html", msgProfileEditTitle, msgAvatarInvalid,
		)
		return
	}

	name := fmt.Sprintf(
		"user-%d-%d%s", session.User.ID, time.Now().UTC().UnixNano(), extension,
	)
	relative := filepath.ToSlash(filepath.Join("avatars", name))
	target, ok := h.avatarPath(relative)
	if !ok {
		h.logger.Printf("invalid avatar upload path: %q", relative)
		h.profileTemplate(
			w, r, "profile_edit.html", msgProfileEditTitle, msgAvatarSaveFailed,
		)
		return
	}

	if err := os.MkdirAll(filepath.Dir(target), 0o755); err != nil {
		h.logger.Printf("create avatar directory: %v", err)
		h.profileTemplate(
			w, r, "profile_edit.html", msgProfileEditTitle, msgAvatarSaveFailed,
		)
		return
	}

	if err := os.WriteFile(target, normalized, 0o644); err != nil {
		h.logger.Printf("write avatar: %v", err)
		h.profileTemplate(
			w, r, "profile_edit.html", msgProfileEditTitle, msgAvatarSaveFailed,
		)
		return
	}

	previous := session.User.AvatarImage
	if err := h.store.UpdateUserAvatar(r.Context(), session.User.ID, relative); err != nil {
		_ = os.Remove(target)
		h.logger.Printf("save avatar path: %v", err)
		h.profileTemplate(
			w, r, "profile_edit.html", msgProfileEditTitle, msgAvatarSaveFailed,
		)
		return
	}

	h.removeAvatar(previous)
	http.Redirect(w, r, "/profile/edit?avatar=saved", http.StatusSeeOther)
}

func (h *Handler) avatarDelete(w http.ResponseWriter, r *http.Request) {
	session := h.currentUser(r)
	previous := session.User.AvatarImage

	if previous != "" {
		if err := h.store.UpdateUserAvatar(r.Context(), session.User.ID, ""); err != nil {
			h.logger.Printf("clear avatar path: %v", err)
			h.profileTemplate(
				w, r, "profile_edit.html", msgProfileEditTitle, msgAvatarDelFailed,
			)
			return
		}
		h.removeAvatar(previous)
	}

	http.Redirect(w, r, "/profile/edit?avatar=deleted", http.StatusSeeOther)
}

// avatarImage serves an uploaded avatar to signed-in users of the portal.
func (h *Handler) avatarImage(w http.ResponseWriter, r *http.Request) {
	userID, err := strconv.Atoi(r.PathValue("id"))
	if err != nil || userID <= 0 {
		http.NotFound(w, r)
		return
	}

	relative, err := h.store.UserAvatar(r.Context(), userID)
	if errors.Is(err, sql.ErrNoRows) {
		http.NotFound(w, r)
		return
	}
	if err != nil {
		h.logger.Printf("load avatar path: %v", err)
		http.Error(w, "avatar error", http.StatusInternalServerError)
		return
	}
	if relative == "" {
		http.NotFound(w, r)
		return
	}

	path, ok := h.avatarPath(relative)
	if !ok {
		http.NotFound(w, r)
		return
	}

	file, err := os.Open(path)
	if err != nil {
		if !errors.Is(err, os.ErrNotExist) {
			h.logger.Printf("open avatar: %v", err)
		}
		http.NotFound(w, r)
		return
	}
	defer file.Close()

	info, err := file.Stat()
	if err != nil {
		http.NotFound(w, r)
		return
	}

	contentType, extension := avatarFileType(relative)
	if contentType == "" {
		http.NotFound(w, r)
		return
	}

	w.Header().Set("Content-Type", contentType)
	w.Header().Set("X-Content-Type-Options", "nosniff")
	w.Header().Set("Cache-Control", "private, max-age=31536000, immutable")
	http.ServeContent(w, r, "avatar"+extension, info.ModTime(), file)
}

func (h *Handler) avatarPath(relative string) (string, bool) {
	clean := filepath.Clean(filepath.FromSlash(strings.TrimSpace(relative)))
	if clean == "" || clean == "." || filepath.IsAbs(clean) ||
		filepath.VolumeName(clean) != "" ||
		strings.HasPrefix(clean, string(os.PathSeparator)) {
		return "", false
	}
	if clean == ".." || strings.HasPrefix(clean, ".."+string(os.PathSeparator)) {
		return "", false
	}
	if !strings.HasPrefix(filepath.ToSlash(clean), "avatars/") {
		return "", false
	}

	return filepath.Join(h.cfg.Paths.Uploads, clean), true
}

func (h *Handler) removeAvatar(relative string) {
	if relative == "" {
		return
	}

	path, ok := h.avatarPath(relative)
	if !ok {
		return
	}
	if err := os.Remove(path); err != nil && !errors.Is(err, os.ErrNotExist) {
		h.logger.Printf("remove avatar file: %v", err)
	}
}

func avatarExtension(contentType string) (string, bool) {
	switch contentType {
	case "image/png":
		return ".png", true
	case "image/jpeg":
		return ".jpg", true
	case "image/gif":
		return ".gif", true
	case "image/webp":
		return ".webp", true
	default:
		return "", false
	}
}

func avatarFileType(relative string) (string, string) {
	switch strings.ToLower(filepath.Ext(relative)) {
	case ".png":
		return "image/png", ".png"
	case ".jpg", ".jpeg":
		return "image/jpeg", ".jpg"
	case ".gif":
		return "image/gif", ".gif"
	case ".webp":
		return "image/webp", ".webp"
	default:
		return "", ""
	}
}

// normalizeAvatarImage crops the image to a centered square and scales it to
// a compact avatar (at most 256x256). This makes phone photos usable even when
// the original file is much larger than the 12 MB upload limit and keeps list
// pages fast. PNG/GIF keep transparency and are stored as PNG; JPEG stays JPEG.
// WebP is not decoded by the standard library and is stored as uploaded.
func normalizeAvatarImage(data []byte, contentType string) ([]byte, string, error) {
	if contentType == "image/webp" {
		return data, ".webp", nil
	}

	source, _, err := image.Decode(bytes.NewReader(data))
	if err != nil {
		return nil, "", err
	}

	bounds := source.Bounds()
	width, height := bounds.Dx(), bounds.Dy()
	if width <= 0 || height <= 0 {
		return nil, "", errors.New("empty image")
	}

	side := width
	if height < side {
		side = height
	}
	offsetX := bounds.Min.X + (width-side)/2
	offsetY := bounds.Min.Y + (height-side)/2

	outputSize := side
	if outputSize > 256 {
		outputSize = 256
	}

	target := image.NewNRGBA(image.Rect(0, 0, outputSize, outputSize))
	scale := float64(side) / float64(outputSize)

	for y := 0; y < outputSize; y++ {
		sourceY0 := float64(y) * scale
		sourceY1 := float64(y+1) * scale
		sampleRows := int(math.Ceil(sourceY1 - sourceY0))
		if sampleRows < 1 {
			sampleRows = 1
		}
		if sampleRows > 6 {
			sampleRows = 6
		}

		for x := 0; x < outputSize; x++ {
			sourceX0 := float64(x) * scale
			sourceX1 := float64(x+1) * scale
			sampleCols := int(math.Ceil(sourceX1 - sourceX0))
			if sampleCols < 1 {
				sampleCols = 1
			}
			if sampleCols > 6 {
				sampleCols = 6
			}

			var red, green, blue, alpha uint64
			var count uint64

			for sy := 0; sy < sampleRows; sy++ {
				sourceY := int(sourceY0 + (float64(sy)+0.5)*(sourceY1-sourceY0)/float64(sampleRows))
				if sourceY >= side {
					sourceY = side - 1
				}

				for sx := 0; sx < sampleCols; sx++ {
					sourceX := int(sourceX0 + (float64(sx)+0.5)*(sourceX1-sourceX0)/float64(sampleCols))
					if sourceX >= side {
						sourceX = side - 1
					}

					sample := color.NRGBAModel.Convert(
						source.At(offsetX+sourceX, offsetY+sourceY),
					).(color.NRGBA)

					red += uint64(sample.R)
					green += uint64(sample.G)
					blue += uint64(sample.B)
					alpha += uint64(sample.A)
					count++
				}
			}

			target.SetNRGBA(x, y, color.NRGBA{
				R: uint8(red / count),
				G: uint8(green / count),
				B: uint8(blue / count),
				A: uint8(alpha / count),
			})
		}
	}

	var buffer bytes.Buffer
	if contentType == "image/jpeg" {
		if err := jpeg.Encode(&buffer, target, &jpeg.Options{Quality: 85}); err != nil {
			return nil, "", err
		}
		return buffer.Bytes(), ".jpg", nil
	}

	if err := png.Encode(&buffer, target); err != nil {
		return nil, "", err
	}
	return buffer.Bytes(), ".png", nil
}
