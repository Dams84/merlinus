package library

import (
	"io"
	"os"
	"path/filepath"
	"strings"

	"github.com/louis49/merlinus/internal/store"
)

// Etiquettes : ce que dit le fichier audio d'une histoire, utile pour lui
// chercher une illustration.
type Etiquettes struct {
	Album string
	// Image : le fichier contient sa propre illustration.
	Image bool
}

// tailleMaxID3 : au-dela, l'etiquette n'est pas lue en entier.
const tailleMaxID3 = 32 << 20

// LireEtiquettes lit le debut du MP3 stocke d'un uuid, ou les etiquettes
// d'origine sont restees. Vide pour un AAC : le passage de M4A a AAC les perd.
func LireEtiquettes(uuid string) (e Etiquettes) {
	dir, err := store.Dir()
	if err != nil {
		return e
	}
	f, err := os.Open(filepath.Join(dir, CheminAudio(uuid, "mp3")))
	if err != nil {
		return e
	}
	defer f.Close()
	data := make([]byte, 10)
	if _, err := io.ReadFull(f, data); err != nil || string(data[:3]) != "ID3" {
		return e
	}
	reste, err := io.ReadAll(io.LimitReader(f, int64(min(tailleSynchsafe(data[6:10]), tailleMaxID3))))
	if err != nil {
		return e
	}
	parcourirID3(append(data, reste...), func(id string, corps []byte) {
		switch id {
		case "TALB":
			e.Album = strings.TrimSpace(decoderTexteID3(corps))
		case "APIC":
			e.Image = e.Image || len(imageAPIC(corps)) > 0
		}
	})
	return e
}
