package app

import (
	"io"
	"log"
	"os"
	"path/filepath"
	"runtime/debug"
	"strings"

	"github.com/louis49/merlinus/internal/store"
)

// tailleMaxJournal : au-dela, le journal est archive en merlinus.log.1 au
// demarrage (un seul fichier precedent garde).
const tailleMaxJournal = 1 << 20

// ouvrirJournal duplique le journal (log.Printf) dans <dossier de donnees>/
// merlinus.log : une app lancee depuis le Finder, le menu Demarrer (pas de
// console sous Windows) ou un lanceur Linux n'a pas de sortie d'erreur visible.
// Contenu : MAC de la boite, uuid, noms de fichiers ; jamais le mot de passe
// Wi-Fi. Echec silencieux : le journal reste alors sur stderr seulement.
func ouvrirJournal() io.Closer {
	dir, err := store.Dir()
	if err != nil {
		return nil
	}
	f, err := ouvrirJournalDans(dir)
	if err != nil {
		return nil
	}
	brancherJournal(f)
	// Plantage de Go (panique hors appel de l'IHM, memoire epuisee) : la trace
	// n'allait que sur stderr, perdue sans console.
	if err := debug.SetCrashOutput(f, debug.CrashOptions{}); err != nil {
		log.Printf("journal : traces de plantage non enregistrees (%v)", err)
	}
	return f
}

// brancherJournal dirige log.Printf vers f. Sans console (app Windows lancee
// depuis l'Explorateur), stderr est invalide : io.MultiWriter s'arrete a la
// premiere ecriture en echec, donc le fichier passe en premier, et stdout/stderr
// sont rediriges vers lui (go-webview2 ecrit ses erreurs sur stdout juste avant
// de fermer l'application).
func brancherJournal(f *os.File) {
	if !fichierValide(os.Stdout) {
		os.Stdout = f
	}
	if !fichierValide(os.Stderr) {
		os.Stderr = f
		log.SetOutput(f)
		return
	}
	log.SetOutput(io.MultiWriter(f, os.Stderr))
}

func fichierValide(f *os.File) bool {
	if f == nil {
		return false
	}
	_, err := f.Stat()
	return err == nil
}

// journalWails recoit les messages de Wails (plantage d'un processus WebView2,
// erreur d'un appel), ecrits par defaut sur stderr seulement. Bornes : une
// erreur d'appel cite le message complet, arbre de travail compris.
type journalWails struct{}

func (journalWails) Print(m string)   { log.Printf("wails : %s", borner(m, 600)) }
func (journalWails) Trace(m string)   { log.Printf("wails trace : %s", borner(m, 600)) }
func (journalWails) Debug(m string)   { log.Printf("wails debug : %s", borner(m, 600)) }
func (journalWails) Info(m string)    { log.Printf("wails info : %s", borner(m, 600)) }
func (journalWails) Warning(m string) { log.Printf("wails attention : %s", borner(m, 600)) }
func (journalWails) Error(m string)   { log.Printf("wails erreur : %s", borner(sansMessage(m), 600)) }

// sansMessage retire d'une erreur d'appel le message de l'IHM qu'elle cite
// ("process message error: <message> -> <erreur>") : il porte les arguments,
// dont le mot de passe Wi-Fi.
func sansMessage(m string) string {
	const debut = "process message error: "
	if !strings.HasPrefix(m, debut) {
		return m
	}
	if i := strings.LastIndex(m, " -> "); i >= 0 {
		return debut + m[i+4:]
	}
	return debut + "(message masque)"
}

func (journalWails) Fatal(m string) {
	log.Printf("wails fatal : %s", borner(m, 600))
	os.Exit(1)
}

// ouvrirJournalDans ouvre dir/merlinus.log en ajout, apres archivage de
// l'ancien s'il depasse tailleMaxJournal.
func ouvrirJournalDans(dir string) (*os.File, error) {
	chemin := filepath.Join(dir, "merlinus.log")
	if st, err := os.Stat(chemin); err == nil && st.Size() > tailleMaxJournal {
		ancien := chemin + ".1"
		_ = os.Remove(ancien) // Windows : Rename n'ecrase pas une cible existante
		_ = os.Rename(chemin, ancien)
	}
	return os.OpenFile(chemin, os.O_CREATE|os.O_WRONLY|os.O_APPEND, 0o600)
}
