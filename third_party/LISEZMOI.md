# go-webview2 v1.0.22, modifié

Copie de github.com/wailsapp/go-webview2 v1.0.22 (licence MIT, conservée), branchée par
le `replace` de `go.mod`. Seul changement : `Chromium.Focus`
(`pkg/edge/chromium.go`) ne ferme plus l'application quand WebView2 refuse le focus.

À retirer, avec le `replace`, quand Wails livrera un correctif équivalent
(https://github.com/wailsapp/wails/pull/6748). En cas de mise à jour de Wails, vérifier la
version de go-webview2 attendue.
