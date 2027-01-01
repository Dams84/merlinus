package app

import (
	"os"
	"regexp"
	"strings"
	"testing"
)

// Plantage releve sous Windows : WebView2 refuse le focus pendant qu'une boite
// de dialogue est ouverte, et go-webview2 fermait alors l'application. Le code
// concerne ne s'execute que sous Windows avec WebView2 : ce test garantit
// seulement que la copie corrigee est bien celle qui est compilee.
func TestFocusRefuseNeFermePasApplication(t *testing.T) {
	mod, err := os.ReadFile("../../go.mod")
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(mod), "replace github.com/wailsapp/go-webview2 => ./third_party/go-webview2") {
		t.Error("go.mod n'utilise plus la copie corrigee de go-webview2")
	}
	src, err := os.ReadFile("../../third_party/go-webview2/pkg/edge/chromium.go")
	if err != nil {
		t.Fatal(err)
	}
	f := regexp.MustCompile(`(?s)func \(e \*Chromium\) Focus\(\) \{.*?\n\}`).Find(src)
	if f == nil || strings.Contains(string(f), "errorCallback") {
		t.Errorf("Focus ferme encore l'application en cas de refus :\n%s", f)
	}
}
