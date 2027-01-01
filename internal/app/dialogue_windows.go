package app

import (
	"log"
	"os"
	"sync"
	"syscall"
	"time"
	"unsafe"
)

var (
	user32                       = syscall.NewLazyDLL("user32.dll")
	procGetForegroundWindow      = user32.NewProc("GetForegroundWindow")
	procGetWindowThreadProcessID = user32.NewProc("GetWindowThreadProcessId")
	procGetClassNameW            = user32.NewProc("GetClassNameW")
)

// surveillerOuvertureDialogue note dans le journal le temps que met la fenetre
// de selection de Windows a apparaitre (elle charge lecteurs reseau et
// extensions de l'Explorateur, hors de notre controle). fin arrete la mesure.
func surveillerOuvertureDialogue() (fin func()) {
	arret := make(chan struct{})
	debut := time.Now()
	go func() {
		t := time.NewTicker(25 * time.Millisecond)
		defer t.Stop()
		for {
			select {
			case <-arret:
				return
			case <-t.C:
				if dialogueAuPremierPlan() {
					log.Printf("import : selecteur de fichiers ouvert en %d ms", time.Since(debut).Milliseconds())
					return
				}
			}
		}
	}()
	var une sync.Once
	return func() { une.Do(func() { close(arret) }) }
}

// dialogueAuPremierPlan : la fenetre active est-elle une boite de dialogue
// (classe "#32770") de ce processus ?
func dialogueAuPremierPlan() bool {
	h, _, _ := procGetForegroundWindow.Call()
	if h == 0 {
		return false
	}
	var pid uint32
	procGetWindowThreadProcessID.Call(h, uintptr(unsafe.Pointer(&pid)))
	if int(pid) != os.Getpid() {
		return false
	}
	var classe [32]uint16
	n, _, _ := procGetClassNameW.Call(h, uintptr(unsafe.Pointer(&classe[0])), uintptr(len(classe)))
	return n > 0 && syscall.UTF16ToString(classe[:]) == "#32770"
}
