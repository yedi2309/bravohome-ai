package media_test

import (
	"testing"

	"github.com/yedi2309/bravohome-ai/backend/internal/domain/media"
	"github.com/yedi2309/bravohome-ai/backend/internal/domain/vo"
)

func photo(primary bool) media.Attachment {
	e := vo.NewID()
	return media.Attachment{ID: vo.NewID(), EntityID: &e, Type: media.TypePhoto, Primary: primary, Path: "g/documents/h", MimeType: "image/jpeg"}
}

func TestAttachmentValidate(t *testing.T) {
	ok := photo(true)
	if err := ok.Validate(); err != nil {
		t.Fatal(err)
	}
	thumb := media.Attachment{ID: vo.NewID(), Type: media.TypeThumbnail, Path: "p", MimeType: "image/webp"}
	if err := thumb.Validate(); err != nil {
		t.Fatal(err)
	}

	cases := map[string]media.Attachment{
		"unknown type":           {EntityID: ok.EntityID, Type: "video", Path: "p"},
		"missing path":           {EntityID: ok.EntityID, Type: media.TypeManual},
		"missing entity":         {Type: media.TypeReceipt, Path: "p"},
		"thumbnail with entity":  {EntityID: ok.EntityID, Type: media.TypeThumbnail, Path: "p"},
		"thumbnail of thumbnail": {ThumbnailID: ok.EntityID, Type: media.TypeThumbnail, Path: "p"},
		"primary thumbnail":      {Type: media.TypeThumbnail, Primary: true, Path: "p"},
		"primary non photo":      {EntityID: ok.EntityID, Type: media.TypeManual, Primary: true, Path: "p"},
	}
	for name, a := range cases {
		if a.Validate() == nil {
			t.Errorf("%s must fail", name)
		}
	}
}

func TestAttachmentHelpers(t *testing.T) {
	link := media.Attachment{MimeType: media.ExternalLinkMime}
	if !link.IsExternalLink() || link.IsImage() {
		t.Fatal("external link")
	}
	p := photo(false)
	if !p.IsImage() || !p.NeedsThumbnail() {
		t.Fatal("photo needs thumbnail")
	}
	th := vo.NewID()
	p.ThumbnailID = &th
	if p.NeedsThumbnail() {
		t.Fatal("already has thumbnail")
	}
	pdf := media.Attachment{Type: media.TypeManual, MimeType: "application/pdf"}
	if pdf.NeedsThumbnail() {
		t.Fatal("pdf has no thumbnail")
	}
}

func TestPickPrimary(t *testing.T) {
	manual := media.Attachment{ID: vo.NewID(), Type: media.TypeManual}
	first, second := photo(false), photo(true)

	explicit := media.PickPrimary([]media.Attachment{manual, first, second})
	implicit := media.PickPrimary([]media.Attachment{manual, first})
	none := media.PickPrimary([]media.Attachment{manual})

	if explicit == nil || *explicit != second.ID {
		t.Fatal("keeps the existing primary")
	}
	if implicit == nil || *implicit != first.ID {
		t.Fatal("falls back to the first photo")
	}
	if none != nil {
		t.Fatal("no photos, no primary")
	}
}

func TestInlineSafety(t *testing.T) {
	safe := []string{"image/jpeg", "image/png; charset=binary", "IMAGE/WEBP", "application/pdf"}
	unsafe := []string{"image/svg+xml", "text/html", "application/javascript", "text/xml", "application/octet-stream"}
	for _, m := range safe {
		if !media.IsInlineSafe(m) {
			t.Errorf("%s should be inline-safe", m)
		}
	}
	for _, m := range unsafe {
		if media.IsInlineSafe(m) {
			t.Errorf("%s must never be served inline", m)
		}
	}
}

func TestIconAndFetchedImageRules(t *testing.T) {
	if ext, ok := media.IconExtension("image/svg+xml"); !ok || ext != "svg" {
		t.Fatal("svg icon")
	}
	if _, ok := media.IconExtension("image/tiff"); ok {
		t.Fatal("tiff icon not allowed")
	}
	if !media.IsThumbnailable("image/heic") || media.IsThumbnailable("image/svg+xml") {
		t.Fatal("thumbnailable formats")
	}
	cases := []struct {
		mime string
		size int64
		ok   bool
	}{
		{"image/jpeg", 50 << 10, true},
		{"image/jpeg", 4 << 10, false},
		{"image/png", 9 << 20, false},
		{"image/svg+xml", 50 << 10, false},
		{"text/html", 50 << 10, false},
	}
	for _, c := range cases {
		if media.IsAcceptableFetchedImage(c.mime, c.size) != c.ok {
			t.Errorf("IsAcceptableFetchedImage(%s, %d) != %v", c.mime, c.size, c.ok)
		}
	}
}

func TestResolveMime(t *testing.T) {
	cases := []struct{ sniffed, declared, want string }{
		{"image/jpeg", "text/html", "image/jpeg"},                                 // manda el contenido
		{"text/html; charset=utf-8", "image/png", "text/html"},                    // HTML disfrazado de imagen
		{"application/octet-stream", "image/heic", "image/heic"},                  // formato no detectable
		{"application/octet-stream", "image/svg+xml", "application/octet-stream"}, // ejecutable
		{"application/octet-stream", "text/html", "application/octet-stream"},
		{"application/octet-stream", "image/png", "application/octet-stream"}, // una imagen real se detectaría
		{"application/octet-stream", "application/zip", "application/zip"},
		{"application/octet-stream", "", "application/octet-stream"},
		{"", "garbage", "application/octet-stream"},
	}
	for _, c := range cases {
		if got := media.ResolveMime(c.sniffed, c.declared); got != c.want {
			t.Errorf("ResolveMime(%q, %q) = %q, want %q", c.sniffed, c.declared, got, c.want)
		}
	}
}
