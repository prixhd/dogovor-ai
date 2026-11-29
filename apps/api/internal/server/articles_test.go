package server

import (
	"bytes"
	"encoding/binary"
	"hash/crc32"
	"image"
	"image/png"
	"io"
	"mime/multipart"
	"net/http"
	"strings"
	"testing"

	"github.com/google/uuid"

	"github.com/dogovor-ai/api/internal/store"
)

func (c *client) uploadImage(name string, data []byte) resp {
	c.t.Helper()
	var body bytes.Buffer
	mw := multipart.NewWriter(&body)
	fw, _ := mw.CreateFormFile("file", name)
	_, _ = fw.Write(data)
	_ = mw.Close()
	req, _ := http.NewRequest("POST", c.base+"/admin/uploads", &body)
	req.Header.Set("Content-Type", mw.FormDataContentType())
	req.Header.Set("X-CSRF-Token", c.csrf())
	req.Header.Set("X-Forwarded-For", c.ip)
	res, err := c.http.Do(req)
	if err != nil {
		c.t.Fatal(err)
	}
	defer func() { _ = res.Body.Close() }()
	b, _ := io.ReadAll(res.Body)
	return resp{res.StatusCode, string(b), res.Header}
}

// pngBytes is a real 4×4 PNG with a text chunk carrying a location.
var pngBytes = func() []byte {
	var b bytes.Buffer
	_ = png.Encode(&b, image.NewRGBA(image.Rect(0, 0, 4, 4)))
	p := b.Bytes()
	text := []byte("tEXtGPS\x0055.75N 37.61E")
	chunk := binary.BigEndian.AppendUint32(nil, uint32(len(text)-4))
	chunk = append(chunk, text...)
	chunk = binary.BigEndian.AppendUint32(chunk, crc32.ChecksumIEEE(text))
	return append(append(append([]byte{}, p[:33]...), chunk...), p[33:]...)
}()

type articleResp struct {
	Article   struct{ ID, Slug, Status, Title string }
	HTML      string
	Toc       []struct{ ID, Text string }
	Templates []struct{ Slug, Title string }
}

func TestArticlesFlow(t *testing.T) {
	ts, s := newTestServer(t, func(s *Server) { s.Cfg.UploadsDir = t.TempDir() })
	user := newClient(t, ts)
	user.register()
	lawyer := newClient(t, ts)
	asRole(t, s, lawyer, store.RoleLawyer)
	for _, c := range []*client{user, lawyer} {
		if r := c.do("GET", "/admin/articles", nil); r.Code != 404 {
			t.Fatalf("no access expected: %d", r.Code)
		}
	}
	ed := newClient(t, ts)
	asRole(t, s, ed, store.RoleEditor)

	slug := "kak-" + uuid.NewString()[:8]
	var created struct{ Article struct{ ID string } }
	r := ed.do("POST", "/admin/articles", map[string]string{"title": "Как составить договор", "slug": slug})
	if r.Code != 201 {
		t.Fatalf("create: %d %s", r.Code, r.Body)
	}
	r.JSON(t, &created)
	id := created.Article.ID
	t.Cleanup(func() { ed.do("DELETE", "/admin/articles/"+id, nil) })
	if r := ed.do("POST", "/admin/articles", map[string]string{"title": "Дубль", "slug": slug}); r.Code != 409 {
		t.Fatalf("duplicate: %d", r.Code)
	}

	// Upload an image; a text file named .png is refused.
	up := ed.uploadImage("cover.png", pngBytes)
	var u struct{ URL string }
	up.JSON(t, &u)
	if up.Code != 201 || !strings.HasPrefix(u.URL, "/api/uploads/") {
		t.Fatalf("upload: %d %s", up.Code, up.Body)
	}
	if served := ed.do("GET", strings.TrimPrefix(u.URL, "/api"), nil); served.Code != 200 || strings.Contains(served.Body, "GPS") || !strings.HasPrefix(served.Body, "\x89PNG") {
		t.Fatalf("served image keeps metadata or is broken: %d", served.Code)
	}
	if r := ed.uploadImage("broken.png", append([]byte("\x89PNG\r\n\x1a\n"), bytes.Repeat([]byte{1}, 64)...)); r.Code != 415 {
		t.Fatalf("broken png: %d", r.Code)
	}
	if r := ed.uploadImage("fake.png", []byte("<svg onload=alert(1)>")); r.Code != 415 {
		t.Fatalf("fake image: %d", r.Code)
	}
	if r := ed.uploadImage("big.png", append(append([]byte{}, pngBytes...), make([]byte, 6<<20)...)); r.Code != 413 {
		t.Fatalf("6 MB image: %d", r.Code)
	}
	img := ed.do("GET", strings.TrimPrefix(u.URL, "/api"), nil)
	if img.Code != 200 || img.Header.Get("Content-Type") != "image/png" || img.Header.Get("X-Content-Type-Options") != "nosniff" {
		t.Fatalf("serve image: %d %v", img.Code, img.Header)
	}

	tag := "аренда-" + uuid.NewString()[:4]
	fields := map[string]any{
		"title": "Как составить договор аренды", "slug": slug, "cover": u.URL,
		"body":     "Вступление.\n\n## Что указать\n\n![схема](" + u.URL + ")\n\n## Как подписать\n\nТекст.",
		"seoTitle": "Договор аренды: как составить", "seoDescription": "Пошагово о договоре аренды квартиры",
		"tags": []string{tag}, "templates": []string{"arenda-zhilya"},
	}
	bad := map[string]any{}
	for k, v := range fields {
		bad[k] = v
	}
	bad["templates"] = []string{"no-such-template"}
	// An unknown (or since unpublished) template is dropped, not a blocker:
	// otherwise the article could never be saved again from the editor.
	var saved struct{ Article struct{ Templates []string } }
	ed.do("PUT", "/admin/articles/"+id, bad).JSON(t, &saved)
	if len(saved.Article.Templates) != 0 {
		t.Fatalf("unknown template must be dropped: %+v", saved)
	}
	badCover := map[string]any{}
	for k, v := range fields {
		badCover[k] = v
	}
	badCover["cover"] = "/api/uploads/../../x"
	if r := ed.do("PUT", "/admin/articles/"+id, badCover); r.Code != 400 {
		t.Fatalf("bad cover: %d", r.Code)
	}
	if r := ed.do("PUT", "/admin/articles/"+id, fields); r.Code != 200 {
		t.Fatalf("save: %d %s", r.Code, r.Body)
	}
	pub := newClient(t, ts)
	if r := pub.do("GET", "/articles/"+slug, nil); r.Code != 404 {
		t.Fatalf("draft must be hidden: %d", r.Code)
	}
	if r := ed.do("POST", "/admin/articles/"+id+"/publish", nil); r.Code != 200 {
		t.Fatalf("publish: %d %s", r.Code, r.Body)
	}
	var a articleResp
	pub.do("GET", "/articles/"+slug, nil).JSON(t, &a)
	if raw := pub.do("GET", "/articles/"+slug, nil).Body; strings.Contains(raw, "authorId") || strings.Contains(raw, `"status"`) {
		t.Fatalf("public article leaks internal fields: %s", raw[:min(300, len(raw))])
	}
	if len(a.Toc) != 2 || !strings.Contains(a.HTML, `<img src="`+u.URL) || len(a.Templates) != 1 || a.Templates[0].Slug != "arenda-zhilya" {
		t.Fatalf("public article: %+v", a)
	}
	var list struct {
		Articles []struct{ Slug, Description string }
		Tags     []string
	}
	pub.do("GET", "/articles?tag="+tag, nil).JSON(t, &list)
	if len(list.Articles) != 1 || list.Articles[0].Description == "" {
		t.Fatalf("by tag: %+v", list)
	}
	pub.do("GET", "/articles?q=АРЕНДЫ", nil).JSON(t, &list)
	found := false
	for _, x := range list.Articles {
		found = found || x.Slug == slug
	}
	if !found {
		t.Fatal("search")
	}
	var pv struct{ HTML string }
	ed.do("POST", "/admin/articles/preview", map[string]string{"body": "<script>x</script>\n\n## Заголовок"}).JSON(t, &pv)
	if strings.Contains(pv.HTML, "<script") || !strings.Contains(pv.HTML, "<h2") {
		t.Fatalf("preview: %s", pv.HTML)
	}
	if r := ed.do("POST", "/admin/articles/"+id+"/unpublish", nil); r.Code != 200 {
		t.Fatalf("unpublish: %d", r.Code)
	}
	if r := pub.do("GET", "/articles/"+slug, nil); r.Code != 404 {
		t.Fatalf("unpublished must be hidden: %d", r.Code)
	}
	if r := ed.do("DELETE", "/admin/articles/"+id, nil); r.Code != 204 {
		t.Fatalf("delete: %d", r.Code)
	}
}
