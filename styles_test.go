package glamour

import (
	"encoding/json"
	"os"
	"path/filepath"
	"reflect"
	"testing"

	"charm.land/glamour/v2/ansi"
	"charm.land/glamour/v2/styles"
)

// TestJSONStylesLeaveOthersAlone guards styles that are shared: the built-in
// ones, and those an app passes to several renderers.
func TestJSONStylesLeaveOthersAlone(t *testing.T) {
	custom := []byte(`{"document": {"margin": 7}, "h1": {"color": "1"}, "code_block": {"chroma": {"text": {"color": "2"}}}}`)
	file := filepath.Join(t.TempDir(), "custom.json")
	if err := os.WriteFile(file, custom, 0o600); err != nil {
		t.Fatal(err)
	}
	for base, style := range styles.DefaultStyles {
		for name, option := range map[string]TermRendererOption{
			"bytes": WithStylesFromJSONBytes(custom),
			"file":  WithStylesFromJSONFile(file),
			"path":  WithStylePath(file),
		} {
			t.Run(base+"/"+name, func(t *testing.T) {
				before, err := json.Marshal(style)
				if err != nil {
					t.Fatal(err)
				}
				r, err := NewTermRenderer(WithStandardStyle(base), option)
				if err != nil {
					t.Fatal(err)
				}
				if got := *r.ansiOptions.Styles.Document.Margin; got != 7 {
					t.Fatalf("got margin %d, want 7", got)
				}
				after, err := json.Marshal(style)
				if err != nil {
					t.Fatal(err)
				}
				if string(before) != string(after) {
					t.Fatalf("the built-in style is now %s", after)
				}
			})
		}
	}
}

// TestJSONStylesKeepTheRest guards the copy that JSON styles are added to.
func TestJSONStylesKeepTheRest(t *testing.T) {
	for name, style := range styles.DefaultStyles {
		r, err := NewTermRenderer(WithStyles(*style), WithStylesFromJSONBytes([]byte(`{}`)))
		if err != nil {
			t.Fatal(err)
		}
		if !reflect.DeepEqual(r.ansiOptions.Styles, *style) {
			t.Errorf("%s changed", name)
		}
	}

	// Every field that is set must survive as well.
	var full ansi.StyleConfig
	fill(reflect.ValueOf(&full).Elem())
	r, err := NewTermRenderer(WithStyles(full), WithStylesFromJSONBytes([]byte(`{}`)))
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(r.ansiOptions.Styles, full) {
		t.Errorf("got %+v, want %+v", r.ansiOptions.Styles, full)
	}
}

func fill(v reflect.Value) {
	switch v.Kind() {
	case reflect.Struct:
		for i := range v.NumField() {
			fill(v.Field(i))
		}
	case reflect.Pointer:
		v.Set(reflect.New(v.Type().Elem()))
		if v.Elem().Kind() == reflect.Struct {
			fill(v.Elem())
		}
	case reflect.String:
		v.SetString("<\x1b[1m&\n")
	case reflect.Uint:
		v.SetUint(3)
	default:
		panic("add " + v.Kind().String())
	}
}
