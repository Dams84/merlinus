package library

import (
	"testing"

	"github.com/louis49/merlinus/internal/store"
)

func TestLireEtiquettes(t *testing.T) {
	poser := func(uuid string, d []byte) {
		if err := store.Save(CheminAudio(uuid, "mp3"), d); err != nil {
			t.Fatal(err)
		}
	}
	album := cadreID3(3, "TALB", append([]byte{0}, "P'tit Loup"...))
	poser("etiq-image", tagID3(3, 0, 16, album, cadreID3(3, "APIC", apic(0, "image/jpeg", []byte("\x00"), fausseImage(300)))))
	poser("etiq-sans", tagID3(4, 0, 0, cadreID3(4, "TALB", append([]byte{3}, "Été"...))))
	poser("etiq-rien", []byte{0xFF, 0xFB, 0x90, 0x00})
	for uuid, attendu := range map[string]Etiquettes{
		"etiq-image":  {Album: "P'tit Loup", Image: true},
		"etiq-sans":   {Album: "Été"},
		"etiq-rien":   {},
		"etiq-absent": {},
	} {
		if e := LireEtiquettes(uuid); e != attendu {
			t.Errorf("%s : %+v, attendu %+v", uuid, e, attendu)
		}
	}
}
