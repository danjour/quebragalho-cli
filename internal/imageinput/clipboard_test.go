package imageinput

import (
	"os"
	"reflect"
	"testing"
)

func TestImageMIMETypesFiltersAndPreservesRaw(t *testing.T) {
	list := []byte("text/plain\nimage/png\n  image/jpeg  \nTARGETS\n" +
		"image/png; rm -rf ~\n")
	got := imageMIMETypes(list)
	want := []string{"image/png", "image/jpeg", "image/png; rm -rf ~"}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("imageMIMETypes = %#v, want %#v", got, want)
	}
}

func TestImageMIMETypesEmpty(t *testing.T) {
	if got := imageMIMETypes([]byte("text/plain\nTARGETS\n")); got != nil {
		t.Fatalf("expected no image types, got %#v", got)
	}
}

func TestReadClipboardImage(t *testing.T) {
	if os.Getenv("QG_CLIPBOARD_INTEGRATION") != "1" {
		t.Skip("defina QG_CLIPBOARD_INTEGRATION=1 para rodar o teste real da área de transferência")
	}
	data, mediaType, err := ReadClipboardImage()
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if data == nil {
		if mediaType != "" {
			t.Fatalf("expected empty media type when no image, got %q", mediaType)
		}
		return
	}
	validTypes := map[string]bool{"image/png": true, "image/jpeg": true, "image/gif": true, "image/webp": true}
	if !validTypes[mediaType] {
		t.Errorf("mediaType = %q, want one of png/jpeg/gif/webp", mediaType)
	}
}
