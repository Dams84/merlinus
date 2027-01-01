// Comportement commun des fenetres (dialogues) : Echap ferme, la tabulation
// reste dedans, le focus revient ou il etait a la fermeture. Et les deux
// fenetres generiques de l'IHM : demande de confirmation et annonce.

import { t } from './i18n.js';
import { esc } from './composants.js';

const FOCUSABLES = 'button:not(:disabled), input:not(:disabled), select:not(:disabled), textarea:not(:disabled), a[href], [tabindex="0"]';

// gererFenetre : modal = element portant l'attribut hidden ; fermer() decide
// lui-meme s'il accepte (ex. refus pendant un envoi).
export function gererFenetre(modal, fermer) {
  let avant = null; // element a qui rendre le focus
  const surFocus = (e) => { if (!modal.contains(e.target)) avant = e.target; };
  const surTouche = (e) => {
    if (modal.hidden || e.defaultPrevented) return;
    // Une autre fenetre est ouverte par-dessus : le clavier est a elle.
    const dessus = Array.from(document.querySelectorAll('.modal-back:not([hidden])')).pop();
    if (dessus && dessus !== modal && (modal.compareDocumentPosition(dessus) & Node.DOCUMENT_POSITION_FOLLOWING)) return;
    if (e.key === 'Escape') { e.preventDefault(); fermer(); return; }
    if (e.key !== 'Tab') return;
    const els = Array.from(modal.querySelectorAll(FOCUSABLES)).filter((x) => x.getClientRects().length);
    if (!els.length) { e.preventDefault(); return; }
    const premier = els[0], dernier = els[els.length - 1];
    const dedans = modal.contains(document.activeElement);
    if (e.shiftKey && (!dedans || document.activeElement === premier)) { e.preventDefault(); dernier.focus(); }
    else if (!e.shiftKey && (!dedans || document.activeElement === dernier)) { e.preventDefault(); premier.focus(); }
  };
  document.addEventListener('focusin', surFocus);
  document.addEventListener('keydown', surTouche);
  const obs = new MutationObserver(() => { if (modal.hidden && avant && avant.isConnected) avant.focus(); });
  obs.observe(modal, { attributes: true, attributeFilter: ['hidden'] });
  return () => {
    document.removeEventListener('focusin', surFocus);
    document.removeEventListener('keydown', surTouche);
    obs.disconnect();
  };
}

// confirmer : resout true si l'utilisateur valide. Le focus part sur "Annuler" :
// une touche Entree de trop ne declenche rien.
export function confirmer(hote, { titre, texte, valider }) {
  return new Promise((fin) => {
    const avant = document.activeElement;
    const fond = document.createElement('div');
    fond.className = 'modal-back confirmation';
    fond.innerHTML = '<div class="onb" role="alertdialog" aria-modal="true" aria-labelledby="confTitre" aria-describedby="confTexte"><div class="inner">'
      + '<h3 id="confTitre">' + esc(titre) + '</h3><p class="sub" id="confTexte">' + esc(texte) + '</p>'
      + '<div class="wifi-actions"><button class="opt-btn" type="button" data-non>' + esc(t('ihm_cancel')) + '</button>'
      + '<button class="danger-btn" type="button" data-oui>' + esc(valider) + '</button></div></div></div>';
    hote.appendChild(fond);
    const clore = (r) => { liberer(); fond.remove(); if (avant && avant.isConnected) avant.focus(); fin(r); };
    const liberer = gererFenetre(fond, () => clore(false));
    fond.querySelector('[data-non]').addEventListener('click', () => clore(false));
    fond.querySelector('[data-oui]').addEventListener('click', () => clore(true));
    fond.addEventListener('mousedown', (e) => { if (e.target === fond) clore(false); });
    fond.querySelector('[data-non]').focus();
  });
}

// annoncer : message bref en bas de fenetre, visible depuis tous les onglets.
let minuterie = 0;
export function annoncer(hote, texte, type) {
  let el = hote.querySelector('.annonce');
  if (!el) { el = document.createElement('div'); el.className = 'annonce'; el.setAttribute('role', 'status'); hote.appendChild(el); }
  clearTimeout(minuterie);
  el.className = 'annonce' + (type ? ' ' + type : '');
  el.textContent = texte;
  el.hidden = false;
  minuterie = setTimeout(() => { el.hidden = true; }, 7000);
}
