// Menu flottant ancre a un bouton (actions d'une histoire, choix d'un dossier).
import { esc, escAttr, icone } from './composants.js';

let fermerOuvert = null; // un seul menu a la fois

// ouvrirMenu resout l'id choisi, ou null (Echap, clic ailleurs).
// items : { id, nom, icone, retrait?, danger?, inactif?, aide? }
export function ouvrirMenu(hote, ancre, { titre, items }) {
  if (fermerOuvert) fermerOuvert(null);
  return new Promise((fin) => {
    const menu = document.createElement('div');
    menu.className = 'catpop menu';
    menu.setAttribute('role', 'menu');
    menu.innerHTML = (titre ? '<div class="catpop-t">' + esc(titre) + '</div>' : '') + items.map((it, i) =>
      '<button type="button" role="menuitem" class="catpop-item' + (it.danger ? ' danger' : '') + (it.retrait ? ' retrait' : '') + '" data-i="' + i + '"'
      + (it.inactif ? ' disabled' : '') + (it.aide ? ' title="' + escAttr(it.aide) + '"' : '') + '>' + icone(it.icone)
      + '<span class="catpop-nom">' + esc(it.nom) + '</span></button>').join('');
    hote.appendChild(menu);
    // Sous le bouton, ou au-dessus s'il n'y a pas la place.
    const r = ancre.getBoundingClientRect();
    const h = menu.offsetHeight;
    menu.style.left = Math.max(8, Math.min(r.left, window.innerWidth - menu.offsetWidth - 8)) + 'px';
    menu.style.top = (r.bottom + 6 + h > window.innerHeight - 8 ? Math.max(8, r.top - h - 6) : r.bottom + 6) + 'px';

    const boutons = [...menu.querySelectorAll('button:not(:disabled)')];
    const clore = (id) => {
      fermerOuvert = null;
      document.removeEventListener('mousedown', dehors, true);
      document.removeEventListener('keydown', touche, true);
      window.removeEventListener('scroll', defile, true);
      menu.remove();
      if (ancre.isConnected) ancre.focus({ preventScroll: true });
      fin(id);
    };
    const dehors = (e) => { if (!menu.contains(e.target)) clore(null); };
    const defile = (e) => { if (e.target !== menu) clore(null); }; // l'ancre a bouge
    const touche = (e) => {
      if (e.key === 'Escape' || e.key === 'Tab') { e.preventDefault(); clore(null); return; }
      const pas = e.key === 'ArrowDown' ? 1 : e.key === 'ArrowUp' ? -1 : 0;
      if (!pas || !boutons.length) return;
      e.preventDefault();
      boutons[(boutons.indexOf(document.activeElement) + pas + boutons.length) % boutons.length].focus();
    };
    fermerOuvert = clore;
    document.addEventListener('mousedown', dehors, true);
    document.addEventListener('keydown', touche, true);
    window.addEventListener('scroll', defile, true);
    menu.addEventListener('click', (e) => { const b = e.target.closest('[data-i]'); if (b) clore(items[+b.dataset.i].id); });
    if (boutons.length) boutons[0].focus({ preventScroll: true });
  });
}
