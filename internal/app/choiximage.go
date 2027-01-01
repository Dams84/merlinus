package app

import (
	"log"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"sync"

	wailsruntime "github.com/wailsapp/wails/v2/pkg/runtime"
)

// Choix d'une illustration sur le disque. Le selecteur est ouvert par le Go et
// non par un <input type="file"> : celui de WebView2 reprend le dernier dossier
// utilise (parfois un lecteur reseau absent) et ne laisse aucune trace dans le
// journal. L'image passe par /imagechoisie et non par la reponse de l'appel :
// une photo de plusieurs Mo n'a pas a transiter par les messages de WebView2.

// tailleMaxImageChoisie : au-dela, ce n'est pas une photo ordinaire.
const tailleMaxImageChoisie = 50 << 20

var (
	muImageChoisie sync.Mutex
	imageChoisie   string // seul fichier que /imagechoisie accepte de servir
)

// ChoisirImage ouvre le selecteur et renvoie le nom du fichier choisi, servi
// ensuite par /imagechoisie ("" si l'utilisateur annule).
func (a *App) ChoisirImage() (string, error) {
	fin := surveillerOuvertureDialogue("image")
	chemin, err := wailsruntime.OpenFileDialog(a.ctx, wailsruntime.OpenDialogOptions{
		Title:            "Choisir une image",
		DefaultDirectory: dossierDepart(ficImage),
		Filters: []wailsruntime.FileFilter{
			{DisplayName: "Images (jpg, png, webp, gif, bmp)", Pattern: "*.jpg;*.jpeg;*.png;*.webp;*.gif;*.bmp"},
		},
	})
	fin()
	if err != nil {
		log.Printf("image : selecteur de fichiers en echec : %v", err)
		return "", err
	}
	if chemin == "" {
		return "", nil
	}
	memoriserDossier(ficImage, filepath.Dir(chemin))
	return retenirImage(chemin)
}

func retenirImage(chemin string) (string, error) {
	st, err := os.Stat(chemin)
	if err != nil {
		log.Printf("image : fichier illisible : %v", err)
		return "", err
	}
	if st.Size() > tailleMaxImageChoisie {
		return "", errIHM("err_perso_trop_gros", "tailleOctets", st.Size(), "maxOctets", int64(tailleMaxImageChoisie))
	}
	muImageChoisie.Lock()
	imageChoisie = chemin
	muImageChoisie.Unlock()
	return filepath.Base(chemin), nil
}

// servirImageChoisie sert la derniere image choisie, et elle seule.
func servirImageChoisie(w http.ResponseWriter, r *http.Request) {
	muImageChoisie.Lock()
	chemin := imageChoisie
	muImageChoisie.Unlock()
	if chemin == "" {
		http.NotFound(w, r)
		return
	}
	d, err := os.ReadFile(chemin)
	if err != nil {
		log.Printf("image : lecture impossible : %v", err)
		http.Error(w, "lecture impossible", http.StatusInternalServerError)
		return
	}
	ct := http.DetectContentType(d)
	if !strings.HasPrefix(ct, "image/") {
		ct = "application/octet-stream"
	}
	w.Header().Set("Content-Type", ct)
	w.Header().Set("Cache-Control", "no-store")
	_, _ = w.Write(d)
}
