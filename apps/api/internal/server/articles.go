package server

import (
	"context"
	"errors"
	"io"
	"net/http"
	"regexp"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"

	"github.com/dogovor-ai/api/internal/articles"
	"github.com/dogovor-ai/api/internal/config"
	"github.com/dogovor-ai/api/internal/httpx"
	"github.com/dogovor-ai/api/internal/store"
	"github.com/dogovor-ai/api/internal/uploads"
)

var (
	articleSlugRe = regexp.MustCompile(`^[a-z0-9-]{3,80}$`)
	// A cover is a file uploaded to this site, by its exact server-made name.
	coverRe = regexp.MustCompile(`^/api/uploads/[a-f0-9]{32}\.(png|jpg|gif|webp)$`)
)

// storage returns the uploads storage (local folder; S3 at the deploy stage).
// uploadStorage picks where article pictures live: the S3 bucket when
// S3_ENDPOINT is set (shared by all instances), else the uploads folder.
func uploadStorage(ctx context.Context, cfg config.Config) (uploads.Storage, error) {
	if cfg.S3Endpoint == "" {
		return uploads.Local{Dir: cfg.UploadsDir}, nil
	}
	ctx, cancel := context.WithTimeout(ctx, 10*time.Second)
	defer cancel()
	return uploads.NewS3(ctx, uploads.S3Config{Endpoint: cfg.S3Endpoint, Bucket: cfg.S3Bucket, AccessKey: cfg.S3AccessKey,
		SecretKey: cfg.S3SecretKey, Region: cfg.S3Region, Insecure: cfg.S3Insecure})
}

func (s *Server) storage() uploads.Storage {
	if s.Uploads != nil {
		return s.Uploads
	}
	return uploads.Local{Dir: s.Cfg.UploadsDir}
}

// ---------- public ----------

type articleCard struct {
	Slug        string     `json:"slug"`
	Title       string     `json:"title"`
	Description string     `json:"description"`
	Cover       string     `json:"cover"`
	Tags        []string   `json:"tags"`
	PublishedAt *time.Time `json:"publishedAt,omitempty"`
}

func description(a store.Article) string {
	if a.SEODescription != "" {
		return a.SEODescription
	}
	return articles.Excerpt(a.Body, 200)
}

func (s *Server) listArticles(w http.ResponseWriter, r *http.Request) {
	q := store.ArticleQuery{Published: true, Tag: strings.ToLower(strings.TrimSpace(r.URL.Query().Get("tag"))), Q: r.URL.Query().Get("q")}
	if utf8.RuneCountInString(q.Q) > 100 || utf8.RuneCountInString(q.Tag) > 30 {
		httpx.Error(w, http.StatusBadRequest, "bad_request", "Слишком длинный запрос")
		return
	}
	list, err := s.Store.ListArticles(r.Context(), q)
	if err != nil {
		s.fail(w, err)
		return
	}
	tags, err := s.Store.ArticleTags(r.Context())
	if err != nil {
		s.fail(w, err)
		return
	}
	out := make([]articleCard, len(list))
	for i, a := range list {
		out[i] = articleCard{Slug: a.Slug, Title: a.Title, Description: description(a), Cover: a.Cover, Tags: a.Tags, PublishedAt: a.PublishedAt}
	}
	httpx.JSON(w, http.StatusOK, map[string]any{"articles": out, "tags": tags})
}

func (s *Server) getArticle(w http.ResponseWriter, r *http.Request) {
	a, err := s.Store.ArticleBySlug(r.Context(), chi.URLParam(r, "slug"), true)
	if s.storeErr(w, err, "Статья не найдена") {
		return
	}
	html, toc, err := articles.Render(a.Body)
	if err != nil {
		s.fail(w, err)
		return
	}
	// Linked templates that are still published (a removed one just disappears).
	templates := []map[string]string{}
	for _, slug := range a.Templates {
		if t, ok := s.Templates.Published().Get(slug); ok {
			templates = append(templates, map[string]string{"slug": t.Slug, "title": t.Title})
		}
	}
	// A dedicated public object: no author id, status or unpublished template slugs.
	pub := map[string]any{"slug": a.Slug, "title": a.Title, "cover": a.Cover, "seoTitle": a.SEOTitle, "tags": a.Tags, "authorName": a.AuthorName, "publishedAt": a.PublishedAt, "updatedAt": a.UpdatedAt}
	httpx.JSON(w, http.StatusOK, map[string]any{"article": pub, "description": description(a), "html": html, "toc": toc, "templates": templates})
}

// uploadsPerHour: picture requests per IP before 429. A page shows a few
// pictures and browsers keep them for a year; guessing names costs a request
// to the paid bucket each.
const uploadsPerHour = 600

func (s *Server) serveUpload(w http.ResponseWriter, r *http.Request) {
	if allowed, err := s.limiter().Hit(r.Context(), "uploads:"+httpx.ClientIP(r, s.Cfg.ProxyHops), uploadsPerHour, time.Hour); err == nil && !allowed {
		httpx.Error(w, http.StatusTooManyRequests, "rate_limited", "Слишком много запросов. Попробуйте позже")
		return
	}
	f, ctype, err := s.storage().Open(r.Context(), chi.URLParam(r, "name"))
	switch {
	case errors.Is(err, uploads.ErrNotFound), errors.Is(err, uploads.ErrName):
		httpx.Error(w, http.StatusNotFound, "not_found", "Файл не найден")
		return
	case err != nil:
		if now, last := time.Now().UnixNano(), s.uploadsLoggedAt.Load(); now-last >= int64(time.Minute) && s.uploadsLoggedAt.CompareAndSwap(last, now) {
			s.Log.Error("uploads: open", "err", err)
		}
		httpx.Error(w, http.StatusServiceUnavailable, "storage_unavailable", "Картинка временно недоступна. Попробуйте позже")
		return
	}
	defer func() { _ = f.Close() }()
	w.Header().Set("Content-Type", ctype)
	w.Header().Set("X-Content-Type-Options", "nosniff")
	w.Header().Set("Cache-Control", "public, max-age=31536000, immutable")
	w.Header().Set("Content-Security-Policy", "default-src 'none'; sandbox")
	if e, ok := f.(interface{ ETag() string }); ok && e.ETag() != "" {
		w.Header().Set("ETag", `"`+strings.Trim(e.ETag(), `"`)+`"`)
	}
	// ServeContent handles HEAD, range and If-None-Match requests.
	http.ServeContent(w, r, "", time.Time{}, f)
}

// ---------- admin ----------

func (s *Server) articleID(w http.ResponseWriter, r *http.Request) (uuid.UUID, bool) {
	id, err := uuid.Parse(chi.URLParam(r, "id"))
	if err != nil {
		httpx.Error(w, http.StatusNotFound, "not_found", "Статья не найдена")
		return uuid.Nil, false
	}
	return id, true
}

func (s *Server) adminListArticles(w http.ResponseWriter, r *http.Request) {
	list, err := s.Store.ListArticles(r.Context(), store.ArticleQuery{})
	if err != nil {
		s.fail(w, err)
		return
	}
	for i := range list {
		list[i].Body = ""
	}
	w.Header().Set("Cache-Control", "no-store")
	httpx.JSON(w, http.StatusOK, map[string]any{"articles": list})
}

func (s *Server) adminCreateArticle(w http.ResponseWriter, r *http.Request) {
	var req struct{ Title, Slug string }
	if err := httpx.Decode(w, r, &req); err != nil {
		httpx.Error(w, http.StatusBadRequest, "bad_request", "Некорректный запрос")
		return
	}
	req.Title = strings.TrimSpace(req.Title)
	if req.Title == "" || utf8.RuneCountInString(req.Title) > 200 || !articleSlugRe.MatchString(req.Slug) {
		httpx.Error(w, http.StatusBadRequest, "bad_request", "Укажите заголовок и адрес: латиница, цифры и дефис, от 3 до 80 знаков")
		return
	}
	a, err := s.Store.CreateArticle(r.Context(), sessionFrom(r).User.ID, req.Title, req.Slug)
	if errors.Is(err, store.ErrSlugTaken) {
		httpx.Error(w, http.StatusConflict, "slug_taken", "Такой адрес уже занят")
		return
	}
	if err != nil {
		s.fail(w, err)
		return
	}
	s.logAudit(r, "article.create", a.Slug, nil)
	httpx.JSON(w, http.StatusCreated, map[string]any{"article": a})
}

func (s *Server) adminGetArticle(w http.ResponseWriter, r *http.Request) {
	id, ok := s.articleID(w, r)
	if !ok {
		return
	}
	a, err := s.Store.GetArticle(r.Context(), id)
	if s.storeErr(w, err, "Статья не найдена") {
		return
	}
	w.Header().Set("Cache-Control", "no-store")
	httpx.JSON(w, http.StatusOK, map[string]any{"article": a})
}

// validateArticle checks the editable fields; it returns a user message.
func (s *Server) validateArticle(f *store.ArticleFields) string {
	f.Title, f.SEOTitle, f.SEODescription = strings.TrimSpace(f.Title), strings.TrimSpace(f.SEOTitle), strings.TrimSpace(f.SEODescription)
	n := utf8.RuneCountInString
	switch {
	case f.Title == "" || n(f.Title) > 200:
		return "Заголовок: от 1 до 200 знаков"
	case !articleSlugRe.MatchString(f.Slug):
		return "Адрес: латиница, цифры и дефис, от 3 до 80 знаков"
	case n(f.Body) > 100000:
		return "Текст длиннее 100 000 знаков"
	case n(f.SEOTitle) > 70:
		return "SEO-заголовок: до 70 знаков"
	case n(f.SEODescription) > 200:
		return "SEO-описание: до 200 знаков"
	case f.Cover != "" && !coverRe.MatchString(f.Cover):
		return "Обложка: загрузите картинку"
	}
	tags := make([]string, 0, len(f.Tags))
	seen := map[string]bool{}
	for _, t := range f.Tags {
		t = strings.ToLower(strings.TrimSpace(t))
		if t == "" || seen[t] {
			continue
		}
		if n(t) > 30 {
			return "Тег: до 30 знаков"
		}
		seen[t] = true
		tags = append(tags, t)
	}
	if len(tags) > 10 {
		return "Не больше 10 тегов"
	}
	f.Tags = tags
	// Unknown or unpublished templates are dropped (a linked template may be
	// unpublished later; that must not block saving the article).
	tpls := []string{}
	seenTpl := map[string]bool{}
	for _, slug := range f.Templates {
		if _, ok := s.Templates.Published().Get(slug); ok && !seenTpl[slug] {
			seenTpl[slug] = true
			tpls = append(tpls, slug)
		}
	}
	if len(tpls) > 6 {
		return "Не больше 6 связанных шаблонов"
	}
	f.Templates = tpls
	return ""
}

func (s *Server) adminSaveArticle(w http.ResponseWriter, r *http.Request) {
	id, ok := s.articleID(w, r)
	if !ok {
		return
	}
	var f store.ArticleFields
	if err := httpx.Decode(w, r, &f); err != nil {
		httpx.Error(w, http.StatusBadRequest, "bad_request", "Некорректный запрос")
		return
	}
	if msg := s.validateArticle(&f); msg != "" {
		httpx.Error(w, http.StatusBadRequest, "bad_request", msg)
		return
	}
	a, err := s.Store.UpdateArticle(r.Context(), id, f)
	if errors.Is(err, store.ErrSlugTaken) {
		httpx.Error(w, http.StatusConflict, "slug_taken", "Такой адрес уже занят")
		return
	}
	if s.storeErr(w, err, "Статья не найдена") {
		return
	}
	s.logAudit(r, "article.save", a.Slug, nil)
	httpx.JSON(w, http.StatusOK, map[string]any{"article": a})
}

func (s *Server) adminArticleStatus(status, action string) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		id, ok := s.articleID(w, r)
		if !ok {
			return
		}
		if status == "published" {
			cur, err := s.Store.GetArticle(r.Context(), id)
			if s.storeErr(w, err, "Статья не найдена") {
				return
			}
			if strings.TrimSpace(cur.Body) == "" {
				httpx.Error(w, http.StatusBadRequest, "empty", "Нельзя опубликовать статью без текста")
				return
			}
		}
		a, err := s.Store.SetArticleStatus(r.Context(), id, status)
		if s.storeErr(w, err, "Статья не найдена") {
			return
		}
		s.logAudit(r, action, a.Slug, nil)
		httpx.JSON(w, http.StatusOK, map[string]any{"article": a})
	}
}

func (s *Server) adminDeleteArticle(w http.ResponseWriter, r *http.Request) {
	id, ok := s.articleID(w, r)
	if !ok {
		return
	}
	a, err := s.Store.GetArticle(r.Context(), id)
	if s.storeErr(w, err, "Статья не найдена") {
		return
	}
	if s.storeErr(w, s.Store.DeleteArticle(r.Context(), id), "Статья не найдена") {
		return
	}
	s.logAudit(r, "article.delete", a.Slug, nil)
	w.WriteHeader(http.StatusNoContent)
}

func (s *Server) adminPreviewArticle(w http.ResponseWriter, r *http.Request) {
	var req struct{ Body string }
	if err := httpx.Decode(w, r, &req); err != nil || utf8.RuneCountInString(req.Body) > 100000 {
		httpx.Error(w, http.StatusBadRequest, "bad_request", "Некорректный запрос")
		return
	}
	html, toc, err := articles.Render(req.Body)
	if err != nil {
		s.fail(w, err)
		return
	}
	httpx.JSON(w, http.StatusOK, map[string]any{"html": html, "toc": toc})
}

func (s *Server) adminUpload(w http.ResponseWriter, r *http.Request) {
	r.Body = http.MaxBytesReader(w, r.Body, uploads.MaxSize+1<<16)
	file, _, err := r.FormFile("file")
	if err != nil {
		var tooBig *http.MaxBytesError
		if errors.As(err, &tooBig) {
			httpx.Error(w, http.StatusRequestEntityTooLarge, "file_too_large", "Картинка больше 5 МБ")
			return
		}
		httpx.Error(w, http.StatusBadRequest, "bad_request", "Прикрепите картинку")
		return
	}
	defer func() { _ = file.Close() }()
	data, err := io.ReadAll(io.LimitReader(file, uploads.MaxSize+1))
	if err != nil {
		httpx.Error(w, http.StatusBadRequest, "bad_request", "Не удалось прочитать файл")
		return
	}
	// Location, camera and author metadata never reach the public site.
	if len(data) <= uploads.MaxSize {
		if clean, err := uploads.StripMetadata(data); err == nil {
			data = clean
		} else if errors.Is(err, uploads.ErrBroken) {
			httpx.Error(w, http.StatusUnsupportedMediaType, "unsupported_file", "Файл повреждён: сохраните картинку заново и загрузите ещё раз")
			return
		}
	}
	name, err := s.storage().Save(r.Context(), data)
	switch {
	case errors.Is(err, uploads.ErrTooBig):
		httpx.Error(w, http.StatusRequestEntityTooLarge, "file_too_large", "Картинка больше 5 МБ")
		return
	case errors.Is(err, uploads.ErrType):
		httpx.Error(w, http.StatusUnsupportedMediaType, "unsupported_file", "Поддерживаются PNG, JPEG, WebP и GIF")
		return
	case err != nil:
		s.fail(w, err)
		return
	}
	s.logAudit(r, "upload", name, nil)
	httpx.JSON(w, http.StatusCreated, map[string]string{"url": "/api/uploads/" + name})
}
