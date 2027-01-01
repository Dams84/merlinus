// Reduction des images choisies par l'utilisateur AVANT de les garder dans
// l'arbre de travail : une photo de telephone y pesait plusieurs Mo, renvoyes et
// redecodes a chaque edition. La boite n'affiche que du 128x128 ; 256 px suffit
// (meme taille que les illustrations generees, cf. illustration-cat.js).

const COTE_MAX = 256;
// Une data URL plus longue n'est pas passee par ici (version anterieure).
const LONGUEUR_MAX = 200000;

// reduireImage : Blob/File ou data URL -> data URL JPEG, proportions gardees,
// orientation EXIF appliquee par le navigateur, transparence sur fond blanc.
// Rejette si le navigateur ne sait pas lire l'image (ex. HEIC).
export async function reduireImage(source) {
  const url = typeof source === 'string' ? source : URL.createObjectURL(source);
  try {
    const im = new Image();
    im.src = url;
    await im.decode();
    const w = im.naturalWidth, h = im.naturalHeight;
    if (!w || !h) throw new Error('image sans dimensions');
    const k = Math.min(1, COTE_MAX / Math.max(w, h));
    const cv = document.createElement('canvas');
    cv.width = Math.max(1, Math.round(w * k));
    cv.height = Math.max(1, Math.round(h * k));
    const c = cv.getContext('2d');
    c.fillStyle = '#fff';
    c.fillRect(0, 0, cv.width, cv.height);
    c.imageSmoothingQuality = 'high';
    c.drawImage(im, 0, 0, cv.width, cv.height);
    return cv.toDataURL('image/jpeg', 0.92);
  } finally {
    if (typeof source !== 'string') URL.revokeObjectURL(url);
  }
}

// aReduire : image enregistree par une version anterieure, trop lourde ou dans
// un format que le Go ne decode pas (il refuserait toute la synchronisation).
function aReduire(img) {
  return img.length > LONGUEUR_MAX || !/^data:image\/(jpeg|png|webp);/i.test(img);
}

// allegerArbre reduit sur place les images de l'arbre qui en ont besoin.
// remplacer(noeud) fournit une illustration quand l'image est illisible. Renvoie
// le nombre d'images modifiees.
export async function allegerArbre(noeuds, remplacer) {
  let n = 0;
  for (const nd of noeuds || []) {
    if (nd._img && aReduire(nd._img)) {
      try { nd._img = await reduireImage(nd._img); }
      catch (_) { await remplacer(nd); }
      n++;
    }
    if (Array.isArray(nd.child)) n += await allegerArbre(nd.child, remplacer);
  }
  return n;
}
